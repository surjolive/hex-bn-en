package main

// Extra options Boss asked for (2026-12-29): minimize (taskbar +
// tray), complete tray menu (pause/resume, settings, test, restart,
// exit), uninstall (shortcut/autostart/models/logs/settings + the
// EXE itself, Windows Apps entry), hotkey change, mic select, open
// log/model folders, delete models, update check, About/version.
//
// This file holds the pure, unit-tested logic; the Win32 wiring is
// in options_windows.go.

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const appVersion = "1.2.0"
const appName = "Hex Dictate — বাংলা + English"
const updateRepo = "surjolive/hex-bn-en"

// ---------- hotkey choices ----------

// Virtual-key codes for the selectable dictation keys. Bengali and
// English lists never overlap, so the two can never collide.
var hotkeyChoicesBn = []int{0x78, 0x77, 0x76, 0x75} // F9 F8 F7 F6
var hotkeyChoicesEn = []int{0x79, 0x7A, 0x7B, 0x74} // F10 F11 F12 F5

func keyName(vk int) string {
	if vk >= 0x70 && vk <= 0x7B {
		return fmt.Sprintf("F%d", vk-0x70+1)
	}
	return fmt.Sprintf("key%d", vk)
}

// nextHotkey cycles a language's key through its choices.
func nextHotkey(lang string, cur int) int {
	choices := hotkeyChoicesBn
	if lang == "en" {
		choices = hotkeyChoicesEn
	}
	for i, c := range choices {
		if c == cur {
			return choices[(i+1)%len(choices)]
		}
	}
	return choices[0]
}

func validHotkey(lang string, vk int) bool {
	choices := hotkeyChoicesBn
	if lang == "en" {
		choices = hotkeyChoicesEn
	}
	for _, c := range choices {
		if c == vk {
			return true
		}
	}
	return false
}

// ---------- version compare (update check) ----------

// compareVersions: -1 if a<b, 0 equal, 1 if a>b. Accepts "v1.2.3".
func compareVersions(a, b string) int {
	parse := func(s string) []int {
		s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "v"))
		var out []int
		for _, p := range strings.Split(s, ".") {
			n, _ := strconv.Atoi(strings.TrimRight(p, "abcdefghijklmnopqrstuvwxyz-"))
			out = append(out, n)
		}
		return out
	}
	pa, pb := parse(a), parse(b)
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// ---------- uninstall plan + cleanup ----------

// uninstallPlan lists, in Bengali, exactly what uninstall removes —
// shown in the confirm dialog so Boss knows before deciding.
func uninstallPlan(keepModels bool) []string {
	plan := []string{
		"Desktop icon (shortcut)",
		"Windows চালু হইলে automatic run (autostart)",
		"Windows Apps list-এর entry",
		"Settings, log file আর engine",
		"hex-dictate.exe file-টা নিজে",
	}
	if keepModels {
		plan = append(plan, "Model গুলা থাকবে (আবার install করলে download লাগবে না)")
	} else {
		plan = append(plan, "Download করা model গুলাও মুছে যাবে (~1.6 GB জায়গা খালি হবে)")
	}
	return plan
}

// cleanupAppDir removes everything in the app dir. keepModels=true
// keeps only models/*.gguf (so a reinstall needs no re-download).
// Returns what was removed (for the log / report).
func cleanupAppDir(dir string, keepModels bool) ([]string, error) {
	var removed []string
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return removed, nil
		}
		return removed, err
	}
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		if keepModels && e.IsDir() && e.Name() == "models" {
			// keep finished .gguf models, drop partial/corrupt files
			sub, _ := os.ReadDir(p)
			for _, s := range sub {
				if !strings.HasSuffix(s.Name(), ".gguf") {
					os.RemoveAll(filepath.Join(p, s.Name()))
					removed = append(removed, filepath.Join("models", s.Name()))
				}
			}
			continue
		}
		if err := os.RemoveAll(p); err == nil {
			removed = append(removed, e.Name())
		}
	}
	if !keepModels {
		os.Remove(dir) // only succeeds when empty
	}
	return removed, nil
}

// deleteModelFiles removes downloaded models (+ partials) to free
// space, keeping settings/logs. Returns bytes freed.
func deleteModelFiles(dir string) (int64, error) {
	modelsDir := filepath.Join(dir, "models")
	entries, err := os.ReadDir(modelsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	var freed int64
	for _, e := range entries {
		p := filepath.Join(modelsDir, e.Name())
		if st, err := os.Stat(p); err == nil && !e.IsDir() {
			freed += st.Size()
		}
		os.RemoveAll(p)
	}
	return freed, nil
}

// selfDeleteBatch builds the .bat that waits for this process to
// exit, then deletes the EXE (a running EXE cannot delete itself),
// the log beside it, and optionally the whole app dir. It deletes
// itself last. Paths are quoted; % is escaped for batch.
func selfDeleteBatch(exe, appDirPath string, removeAppDir bool) string {
	esc := func(s string) string { return strings.ReplaceAll(s, "%", "%%") }
	var b strings.Builder
	b.WriteString("@echo off\r\n")
	b.WriteString("for /l %%i in (1,1,30) do (\r\n")
	b.WriteString(fmt.Sprintf("  del /f /q \"%s\" >nul 2>&1\r\n", esc(exe)))
	b.WriteString(fmt.Sprintf("  if not exist \"%s\" goto done\r\n", esc(exe)))
	b.WriteString("  ping -n 2 127.0.0.1 >nul\r\n")
	b.WriteString(")\r\n")
	b.WriteString(":done\r\n")
	logBeside := filepath.Join(filepath.Dir(exe), "hex-dictate.log")
	b.WriteString(fmt.Sprintf("del /f /q \"%s\" >nul 2>&1\r\n", esc(logBeside)))
	if removeAppDir && appDirPath != "" {
		// retry: the log file may still be open for a moment
		b.WriteString("for /l %%i in (1,1,30) do (\r\n")
		b.WriteString(fmt.Sprintf("  rmdir /s /q \"%s\" >nul 2>&1\r\n", esc(appDirPath)))
		b.WriteString(fmt.Sprintf("  if not exist \"%s\" goto cleaned\r\n", esc(appDirPath)))
		b.WriteString("  ping -n 2 127.0.0.1 >nul\r\n")
		b.WriteString(")\r\n")
		b.WriteString(":cleaned\r\n")
	}
	b.WriteString("del /f /q \"%~f0\" >nul 2>&1\r\n")
	return b.String()
}

// ---------- startup freeze fix (v1.2.0) ----------

// takeoverDecision: what a newly started copy should do when another
// copy already holds the single-instance mutex. Boss's old copy froze
// at startup ("Not Responding") and every new launch just focused the
// frozen window and exited, so the fix could never start. Now: a
// responsive same-version copy is focused; a frozen copy, or any
// older-version copy, is terminated and replaced.
func takeoverDecision(existingVersion, myVersion string, responsive bool) string {
	if existingVersion != "" && compareVersions(existingVersion, myVersion) < 0 {
		return "replace" // older build (possibly the frozen one)
	}
	if !responsive {
		return "replace" // frozen: window does not answer
	}
	return "focus"
}

// clampScroll keeps the vertical scroll offset inside the content.
func clampScroll(offset, contentH, viewH int) int {
	maxOff := contentH - viewH
	if maxOff < 0 {
		maxOff = 0
	}
	if offset < 0 {
		return 0
	}
	if offset > maxOff {
		return maxOff
	}
	return offset
}

// fitWindowSize caps the window to the work area so it always fits
// 1366x768 at 100%/125%/150% DPI (content scrolls when capped).
func fitWindowSize(wantW, wantH, workW, workH int) (int, int) {
	w, h := wantW, wantH
	if workW > 0 && w > workW-8 {
		w = workW - 8
	}
	if workH > 0 && h > workH-8 {
		h = workH - 8
	}
	if w < 320 {
		w = 320
	}
	if h < 300 {
		h = 300
	}
	return w, h
}
