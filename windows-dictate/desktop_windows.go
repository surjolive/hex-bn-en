//go:build windows

package main

// Desktop icon + Windows auto-run.
//
// Boss: "desktop icon create করো, click করলে automatic run হয়,
// বারবার exe-তে click করতে না হয়।"
//  - First run: creates Desktop shortcut "Hex Dictate (বাংলা-English)"
//    (slash is illegal in a file name) with the app icon, and turns
//    ON auto-run at Windows startup (HKCU Run key, starts in tray).
//  - Every run: if the EXE was moved, the shortcut + auto-run entry
//    are refreshed to the new path.
//  - Window toggles: "Desktop icon বানাও" button and
//    "Windows চালু হইলে automatic run" checkbox (default ON).

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	advapi32 = syscall.NewLazyDLL("advapi32.dll")

	pSHGetFolderPathW = shell32.NewProc("SHGetFolderPathW")
	pRegOpenKeyExW    = advapi32.NewProc("RegOpenKeyExW")
	pRegSetValueExW   = advapi32.NewProc("RegSetValueExW")
	pRegQueryValueExW = advapi32.NewProc("RegQueryValueExW")
	pRegDeleteValueW  = advapi32.NewProc("RegDeleteValueW")
	pRegCloseKey      = advapi32.NewProc("RegCloseKey")
)

const (
	csidlDesktop    = 0x0010
	hkeyCurrentUser = 0x80000001
	keySetValue     = 0x0002
	keyQueryValue   = 0x0001
	regSz           = 1

	shortcutName = "Hex Dictate (বাংলা-English).lnk"
	runValueName = "HexDictate"
	runKeyPath   = `Software\Microsoft\Windows\CurrentVersion\Run`
)

func exePath() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

func desktopDir() string {
	buf := make([]uint16, 520)
	r, _, _ := pSHGetFolderPathW.Call(0, csidlDesktop, 0, 0,
		uintptr(unsafe.Pointer(&buf[0])))
	if r == 0 {
		if s := syscall.UTF16ToString(buf); s != "" {
			return s
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, "Desktop")
	}
	return ""
}

// createDesktopShortcut writes/refreshes the Desktop .lnk.
// Returns the shortcut path.
func createDesktopShortcut() (string, error) {
	exe := exePath()
	dir := desktopDir()
	if exe == "" || dir == "" {
		return "", os.ErrNotExist
	}
	os.MkdirAll(dir, 0o755)
	data := buildLNK(exe, "", filepath.Dir(exe), exe,
		"Hex Dictate — মুখে বলো, লেখা cursor-এ বসবে (F9 বাংলা / F10 English)")
	// Bengali name first; ASCII fallback if the filesystem refuses it
	for _, name := range []string{shortcutName, "Hex Dictate (Bangla-English).lnk"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			logLine("SHORTCUT write failed %s: %v", path, err)
			continue
		}
		logLine("SHORTCUT created %s -> %s", path, exe)
		return path, nil
	}
	return "", os.ErrPermission
}

// refreshShortcutIfMoved updates an existing shortcut whose target
// no longer matches this EXE (Boss moved the file).
func refreshShortcutIfMoved() {
	dir := desktopDir()
	if dir == "" {
		return
	}
	path := filepath.Join(dir, shortcutName)
	data, err := os.ReadFile(path)
	if err != nil {
		return // no shortcut: only first-run/button creates it
	}
	if tgt := lnkTarget(data); tgt != "" && !strings.EqualFold(tgt, exePath()) {
		logLine("SHORTCUT target moved %s -> %s, refreshing", tgt, exePath())
		createDesktopShortcut()
	}
}

func regOpenRun(access uintptr) uintptr {
	var h uintptr
	r, _, _ := pRegOpenKeyExW.Call(hkeyCurrentUser,
		uintptr(unsafe.Pointer(u16(runKeyPath))), 0, access,
		uintptr(unsafe.Pointer(&h)))
	if r != 0 {
		logLine("REG open Run failed code=%d", r)
		return 0
	}
	return h
}

// autostartCommand is what Windows runs at sign-in: tray mode, so
// Boss never has to click anything — F9/F10 just work.
func autostartCommand() string { return `"` + exePath() + `" --tray` }

func setAutostart(on bool) bool {
	h := regOpenRun(keySetValue)
	if h == 0 {
		return false
	}
	defer pRegCloseKey.Call(h)
	if on {
		u, _ := syscall.UTF16FromString(autostartCommand())
		r, _, _ := pRegSetValueExW.Call(h,
			uintptr(unsafe.Pointer(u16(runValueName))), 0, regSz,
			uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)*2))
		logLine("AUTOSTART on=%v code=%d cmd=%s", r == 0, r, autostartCommand())
		return r == 0
	}
	r, _, _ := pRegDeleteValueW.Call(h, uintptr(unsafe.Pointer(u16(runValueName))))
	logLine("AUTOSTART off code=%d", r)
	return r == 0 || r == 2 // 2 = was not there
}

// autostartEnabled reads the real registry state (source of truth
// for the checkbox). Also refreshes a stale path (EXE moved).
func autostartEnabled() bool {
	h := regOpenRun(keyQueryValue)
	if h == 0 {
		return false
	}
	defer pRegCloseKey.Call(h)
	buf := make([]uint16, 1024)
	size := uint32(len(buf) * 2)
	var typ uint32
	r, _, _ := pRegQueryValueExW.Call(h,
		uintptr(unsafe.Pointer(u16(runValueName))), 0,
		uintptr(unsafe.Pointer(&typ)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)))
	if r != 0 {
		return false
	}
	val := syscall.UTF16ToString(buf)
	if val != autostartCommand() {
		logLine("AUTOSTART stale %q -> refreshing", val)
		setAutostart(true)
	}
	return true
}

// firstRunSetup: once only — desktop icon + auto-run ON.
func firstRunSetup() {
	if settingFirstRunDone {
		refreshShortcutIfMoved()
		autostartEnabled() // refresh stale path if enabled
		return
	}
	if _, err := createDesktopShortcut(); err == nil {
		setStatus("Desktop icon বানানো হইছে!",
			"Desktop-এ \"Hex Dictate (বাংলা-English)\" icon আছে — ওখানে click করলেই চলবে। Windows চালু হইলেও automatic tray-তে চালু হবে।")
	}
	setAutostart(true)
	settingAutostart = true
	settingFirstRunDone = true
	saveSettings()
	logLine("FIRSTRUN setup done")
}
