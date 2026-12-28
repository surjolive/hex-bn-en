//go:build windows

package main

// Win32 wiring for the extra options (see options.go for the pure
// logic): minimize, full tray menu actions, uninstall (+ Windows
// Apps entry), hotkey/mic change, folders, delete models, update
// check, About. Heavy work always runs in goroutines — the window
// never freezes.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	pRegCreateKeyExW   = advapi32.NewProc("RegCreateKeyExW")
	pRegDeleteKeyW     = advapi32.NewProc("RegDeleteKeyW")
	pWaveInGetDevCapsW = winmm.NewProc("waveInGetDevCapsW")
	pCloseHandle       = kernel32.NewProc("CloseHandle")
)

const (
	uninstallKeyPath = `Software\Microsoft\Windows\CurrentVersion\Uninstall\HexDictate`
	regDword         = 4
	keyAllAccess     = 0xF003F

	mbOK            = 0x00000000
	mbYesNo         = 0x00000004
	mbYesNoCancel   = 0x00000003
	mbIconQuestion  = 0x00000020
	mbIconInfo      = 0x00000040
	mbIconError     = 0x00000010
	mbSetForeground = 0x00010000
	idYes           = 6
	idNo            = 7
	idCancel        = 2

	swMinimize = 6
)

// extra window button handles (created in createMainWindow)
var (
	hBtnMinimize   uintptr
	hBtnExit       uintptr
	hBtnHotBn      uintptr
	hBtnHotEn      uintptr
	hBtnMic        uintptr
	hBtnPause      uintptr
	hBtnRestart    uintptr
	hBtnUpdate     uintptr
	hBtnAbout      uintptr
	hBtnLogFolder  uintptr
	hBtnModelDir   uintptr
	hBtnDelModels  uintptr
	hBtnUninstall  uintptr
	hOptionsStatus uintptr
)

func messageBox(text, title string, flags uintptr) int {
	r, _, _ := pMessageBoxW.Call(hwndMain,
		uintptr(unsafe.Pointer(u16(text))),
		uintptr(unsafe.Pointer(u16(title))),
		flags|mbSetForeground)
	return int(r)
}

// ---------- minimize / exit / restart / pause ----------

func minimizeToTaskbar() {
	// Normal taskbar minimize (window keeps a taskbar button;
	// click it to bring the window back). Hotkeys keep working.
	pShowWindow.Call(hwndMain, swMinimize)
	logLine("MINIMIZE to taskbar")
}

func quitApp() {
	quitting = true
	trayRemove()
	if hookHandle != 0 {
		pUnhookWindowsHookEx.Call(hookHandle)
	}
	pPostQuitMessage.Call(0)
	logLine("EXIT (full quit)")
}

func restartApp() {
	exe := exePath()
	if exe == "" {
		return
	}
	cmd := exec.Command(exe, "--restart-wait")
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		setStatus("Restart হইলো না", err.Error())
		logLine("RESTART spawn failed %v", err)
		return
	}
	logLine("RESTART spawned pid=%d, quitting old", cmd.Process.Pid)
	quitApp()
}

func pauseLabel() string {
	if settingPaused {
		return "▶ Hotkey আবার চালু করো (Resume)"
	}
	return "⏸ Hotkey pause করো"
}

func togglePause() {
	settingPaused = !settingPaused
	saveSettings()
	if hBtnPause != 0 {
		pSetWindowTextW.Call(hBtnPause, uintptr(unsafe.Pointer(u16(pauseLabel()))))
	}
	if settingPaused {
		setStatus("Hotkey pause আছে", keyName(settingHotBn)+"/"+keyName(settingHotEn)+" চাপলে এখন কিছু হবে না। Resume চাপলে আবার চলবে। Window-এর button দিয়ে এখনো বলা যাবে।")
		trayBalloon("Hex Dictate hotkey pause আছে — tray থেকে Resume করো।")
	} else {
		setStatus("Ready — "+keyName(settingHotBn)+" বাংলা / "+keyName(settingHotEn)+" English",
			"Hotkey আবার চালু। Cursor যেখানে রাখবা লেখা সেখানে বসবে।")
	}
	logLine("PAUSE=%v", settingPaused)
}

// ---------- hotkey + mic change ----------

func refreshOptionLabels() {
	if hBtnHotBn != 0 {
		pSetWindowTextW.Call(hBtnHotBn, uintptr(unsafe.Pointer(u16("বাংলা key: "+keyName(settingHotBn)+" (বদলাও)"))))
	}
	if hBtnHotEn != 0 {
		pSetWindowTextW.Call(hBtnHotEn, uintptr(unsafe.Pointer(u16("English key: "+keyName(settingHotEn)+" (change)"))))
	}
	if hBtnMic != 0 {
		pSetWindowTextW.Call(hBtnMic, uintptr(unsafe.Pointer(u16("🎤 Mic: "+micLabel()+" (বদলাও)"))))
	}
	if hBtnPause != 0 {
		pSetWindowTextW.Call(hBtnPause, uintptr(unsafe.Pointer(u16(pauseLabel()))))
	}
	// main dictation buttons show the current keys too
	if hBtnBn != 0 {
		pSetWindowTextW.Call(hBtnBn, uintptr(unsafe.Pointer(u16("বাংলা বলো  ("+keyName(settingHotBn)+")"))))
	}
	if hBtnEn != 0 {
		pSetWindowTextW.Call(hBtnEn, uintptr(unsafe.Pointer(u16("Speak English  ("+keyName(settingHotEn)+")"))))
	}
}

func cycleHotkey(lang string) {
	if lang == "bn" {
		settingHotBn = nextHotkey("bn", settingHotBn)
	} else {
		settingHotEn = nextHotkey("en", settingHotEn)
	}
	saveSettings()
	refreshOptionLabels()
	setStatus("Hotkey বদলানো হইছে",
		"বাংলা = "+keyName(settingHotBn)+", English = "+keyName(settingHotEn)+"। Backup Ctrl+Alt+B / Ctrl+Alt+E আগের মতোই।")
	logLine("HOTKEY bn=%s en=%s", keyName(settingHotBn), keyName(settingHotEn))
}

type waveInCaps struct {
	wMid           uint16
	wPid           uint16
	vDriverVersion uint32
	szPname        [32]uint16
	dwFormats      uint32
	dwChannels     uint32
	wReserved1     uint16
}

// micDevices lists Windows recording devices (waveIn).
func micDevices() []string {
	n, _, _ := pWaveInGetNumDevs.Call()
	var names []string
	for i := uintptr(0); i < n; i++ {
		var caps waveInCaps
		r, _, _ := pWaveInGetDevCapsW.Call(i, uintptr(unsafe.Pointer(&caps)), unsafe.Sizeof(caps))
		if r == 0 {
			names = append(names, syscall.UTF16ToString(caps.szPname[:]))
		} else {
			names = append(names, fmt.Sprintf("Mic %d", i+1))
		}
	}
	return names
}

// Mic device names are cached by a background goroutine: waveIn
// enumeration can block for seconds on a broken/Bluetooth audio
// driver, and it must never run on the UI thread.
var micCacheMu sync.Mutex
var micCache []string

func refreshMicCacheAsync() {
	safeGo("mic-enum", func() {
		devs := micDevices()
		micCacheMu.Lock()
		micCache = devs
		micCacheMu.Unlock()
		logLine("MIC devices=%v", devs)
		postUI(wmStatusUpdate)
	})
}

func cachedMicDevices() []string {
	micCacheMu.Lock()
	defer micCacheMu.Unlock()
	return append([]string(nil), micCache...)
}

func micLabel() string {
	if settingMic < 0 {
		return "Default (Windows-এরটা)"
	}
	devs := cachedMicDevices()
	if settingMic < len(devs) {
		name := devs[settingMic]
		if len([]rune(name)) > 28 {
			name = string([]rune(name)[:28]) + "…"
		}
		return name
	}
	return "Mic " + fmt.Sprint(settingMic+1)
}

func cycleMic() {
	devs := cachedMicDevices()
	if len(devs) == 0 {
		refreshMicCacheAsync() // maybe enumeration just hasn't run
	}
	if len(devs) == 0 {
		setStatus("কোনো mic পাওয়া যায় নাই", "Mic লাগানো আছে কিনা আর Windows Settings → Privacy → Microphone ON আছে কিনা দেখো।")
		return
	}
	settingMic++
	if settingMic >= len(devs) {
		settingMic = -1 // back to Windows default
	}
	saveSettings()
	refreshOptionLabels()
	setStatus("Mic বদলানো হইছে", "এখন mic: "+micLabel()+"। Test করো চাপলে level দেখা যাবে।")
	logLine("MIC select=%d (%s) devices=%v", settingMic, micLabel(), devs)
}

// micDeviceID for waveInOpen: WAVE_MAPPER or the chosen index.
func micDeviceID() uintptr {
	if settingMic < 0 {
		return 0xFFFFFFFF
	}
	return uintptr(settingMic)
}

// ---------- folders / delete models / about / update ----------

func openFolder(path string) {
	os.MkdirAll(path, 0o755)
	pShellExecuteW.Call(0, uintptr(unsafe.Pointer(u16("open"))),
		uintptr(unsafe.Pointer(u16(path))), 0, 0, swShow)
	logLine("OPEN folder %s", path)
}

func deleteModelsAction() {
	r := messageBox(
		"Download করা model গুলা মুছে ফেলবা?\n\n"+
			"বাংলা model ~850 MB + English model ~731 MB জায়গা খালি হবে।\n"+
			"পরে বলতে গেলে model আবার download হবে (internet লাগবে)।\n\n"+
			"Yes = মুছে ফেলো, No = রাখো।",
		"Model মুছবা? / Delete models?", mbYesNo|mbIconQuestion)
	if r != idYes {
		return
	}
	safeGo("worker", func() {
		freed, err := deleteModelFiles(appDir())
		invalidateModelCache()
		postUI(wmStatusUpdate)
		if err != nil {
			setStatus("Model মুছতে সমস্যা", err.Error())
			return
		}
		setStatus("Model মুছে ফেলা হইছে", fmt.Sprintf("%.1f GB জায়গা খালি হইলো। বলতে গেলে আবার download হবে।", float64(freed)/1e9))
		logLine("MODELS deleted freed=%d", freed)
	})
}

func aboutBox() {
	messageBox(
		appName+"\nVersion "+appVersion+"\n\n"+
			"মুখে বলো, লেখা cursor-এ বসবে — browser, Notepad, যেকোনো জায়গায়।\n"+
			"বাংলা = "+keyName(settingHotBn)+" চেপে ধরে বলো, English = "+keyName(settingHotEn)+"।\n"+
			"Backup: Ctrl+Alt+B / Ctrl+Alt+E।\n\n"+
			"Model: Bengali Qwen3-ASR fine-tune (sheikhmufrad, Apache-2.0),\n"+
			"English Parakeet Unified (handy-computer, Apache-2.0)।\n"+
			"Engine: transcribe.cpp (MIT)। সব offline চলে, model একবার download।\n\n"+
			"GitHub: github.com/"+updateRepo,
		"About / Hex Dictate সম্পর্কে", mbOK|mbIconInfo)
}

func checkUpdate() {
	setStatus("Update দেখতেছি…", "GitHub-এ নতুন version আছে কিনা যাচাই হইতেছে।")
	safeGo("worker", func() {
		client := &http.Client{Timeout: 20 * time.Second}
		api := os.Getenv("HEX_UPDATE_API")
		if api == "" {
			api = "https://api.github.com/repos/" + updateRepo + "/releases/latest"
		}
		req, _ := http.NewRequest("GET", api, nil)
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "hex-dictate/"+appVersion)
		resp, err := client.Do(req)
		if err != nil {
			setStatus("Update দেখা গেল না", "Internet পাওয়া যাচ্ছে না: "+err.Error())
			logLine("UPDATE check failed %v", err)
			return
		}
		defer resp.Body.Close()
		var rel struct {
			TagName string `json:"tag_name"`
			HTMLURL string `json:"html_url"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil || rel.TagName == "" {
			setStatus("Update দেখা গেল না", "GitHub থেকে উত্তর বুঝা গেল না। পরে আবার চেষ্টা করো।")
			return
		}
		logLine("UPDATE latest=%s current=%s", rel.TagName, appVersion)
		if compareVersions(rel.TagName, appVersion) > 0 {
			setStatus("নতুন version আছে: "+rel.TagName,
				"Browser-এ download page খুলতেছি — নতুন hex-dictate.exe নামাইয়া পুরানটার জায়গায় রাখো।")
			url := rel.HTMLURL
			if url == "" {
				url = "https://github.com/" + updateRepo + "/releases/latest"
			}
			pShellExecuteW.Call(0, uintptr(unsafe.Pointer(u16("open"))),
				uintptr(unsafe.Pointer(u16(url))), 0, 0, swShow)
		} else {
			setStatus("সর্বশেষ version-ই আছে ✓",
				"তোমার version "+appVersion+", GitHub-এ সর্বশেষ "+rel.TagName+"। Update লাগবে না।")
		}
	})
}

// ---------- Windows Apps (uninstall) registry entry ----------

func regSetString(h uintptr, name, value string) {
	u, _ := syscall.UTF16FromString(value)
	pRegSetValueExW.Call(h, uintptr(unsafe.Pointer(u16(name))), 0, regSz,
		uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)*2))
}

func regSetDword(h uintptr, name string, value uint32) {
	pRegSetValueExW.Call(h, uintptr(unsafe.Pointer(u16(name))), 0, regDword,
		uintptr(unsafe.Pointer(&value)), 4)
}

// registerUninstallEntry: Settings → Apps list-এ "Hex Dictate"
// দেখাবে, ওখান থেকে Uninstall চাপলেই --uninstall চলবে।
func registerUninstallEntry() {
	exe := exePath()
	if exe == "" {
		return
	}
	var h uintptr
	var disp uint32
	r, _, _ := pRegCreateKeyExW.Call(hkeyCurrentUser,
		uintptr(unsafe.Pointer(u16(uninstallKeyPath))), 0, 0, 0,
		keyAllAccess, 0, uintptr(unsafe.Pointer(&h)), uintptr(unsafe.Pointer(&disp)))
	if r != 0 {
		logLine("UNINSTALL-ENTRY create failed code=%d", r)
		return
	}
	defer pRegCloseKey.Call(h)
	regSetString(h, "DisplayName", appName)
	regSetString(h, "DisplayVersion", appVersion)
	regSetString(h, "Publisher", "Hex BN+EN (github.com/"+updateRepo+")")
	regSetString(h, "DisplayIcon", exe)
	regSetString(h, "UninstallString", `"`+exe+`" --uninstall`)
	regSetString(h, "InstallLocation", filepath.Dir(exe))
	regSetDword(h, "NoModify", 1)
	regSetDword(h, "NoRepair", 1)
	logLine("UNINSTALL-ENTRY registered %s", exe)
}

func removeUninstallEntry() {
	r, _, _ := pRegDeleteKeyW.Call(hkeyCurrentUser,
		uintptr(unsafe.Pointer(u16(uninstallKeyPath))))
	logLine("UNINSTALL-ENTRY removed code=%d", r)
}

// ---------- uninstall ----------

// confirmUninstall shows exactly what will be removed.
// Yes = remove everything incl. models, No = keep models only,
// Cancel = do nothing.
func confirmUninstall() (proceed, keepModels bool) {
	var b strings.Builder
	b.WriteString("Hex Dictate uninstall করবা?\n\nযা যা মুছে যাবে:\n")
	for _, item := range uninstallPlan(false)[:5] {
		b.WriteString("• " + item + "\n")
	}
	b.WriteString("\nModel গুলা (~1.6 GB) কী করবা?\n")
	b.WriteString("Yes = model-সহ সব মুছে ফেলো\n")
	b.WriteString("No = model রাখো (আবার install করলে download লাগবে না), বাকি সব মুছো\n")
	b.WriteString("Cancel = কিছুই করো না")
	r := messageBox(b.String(), "Uninstall / পুরোপুরি মুছে ফেলো?", mbYesNoCancel|mbIconQuestion)
	switch r {
	case idYes:
		return true, false
	case idNo:
		return true, true
	default:
		return false, false
	}
}

// performUninstall does the cleanup, launches the self-delete
// batch (the running EXE deletes itself after we exit), then quits
// (or exits the process in --uninstall standalone mode).
func performUninstall(keepModels, standalone bool) {
	cancelBusy()
	exe := exePath()
	dir := appDir()
	logLine("UNINSTALL start keepModels=%v standalone=%v exe=%s dir=%s", keepModels, standalone, exe, dir)

	// Desktop shortcut(s)
	if dd := desktopDir(); dd != "" {
		for _, name := range []string{shortcutName, "Hex Dictate (Bangla-English).lnk"} {
			if err := os.Remove(filepath.Join(dd, name)); err == nil {
				logLine("UNINSTALL removed shortcut %s", name)
			}
		}
	}
	setAutostart(false)
	removeUninstallEntry()

	removed, err := cleanupAppDir(dir, keepModels)
	logLine("UNINSTALL cleanup removed=%v err=%v", removed, err)

	if standalone {
		// Tell Boss first, then launch self-delete and exit at once:
		// the batch must not race an open log handle or a dialog
		// Boss is still reading.
		messageBox("Hex Dictate uninstall হইয়া গেছে।\n"+
			"Desktop icon, autostart, settings/log মুছে গেছে"+
			map[bool]string{true: ", model গুলা রাখা হইছে।", false: ", model-সহ সব মুছে গেছে।"}[keepModels],
			"Uninstall শেষ", mbOK|mbIconInfo)
	}
	// Self-delete: batch waits for us to exit, deletes the EXE and
	// the log beside it, and the app dir too when models go.
	batchDir := dir
	if strings.HasPrefix(batchDir, "/") {
		// HEX_MODEL_DIR under Wine: give cmd a Windows path
		batchDir = "Z:" + strings.ReplaceAll(batchDir, "/", `\`)
	}
	batch := selfDeleteBatch(exe, batchDir, !keepModels)
	batPath := filepath.Join(os.TempDir(), "hex-dictate-uninstall.bat")
	if err := os.WriteFile(batPath, []byte(batch), 0o644); err == nil {
		cmd := exec.Command("cmd", "/c", batPath)
		hideWindow(cmd)
		if err := cmd.Start(); err != nil {
			logLine("UNINSTALL self-delete batch failed %v", err)
		} else {
			logLine("UNINSTALL self-delete batch launched %s", batPath)
		}
	} else {
		logLine("UNINSTALL batch write failed %v", err)
	}
	closeLogFiles()
	if standalone {
		os.Exit(0)
	}
	setStatus("Uninstall হইতেছে…", "সব মুছে ফেলা হইছে, app বন্ধ হইতেছে।")
	trayBalloon("Hex Dictate uninstall হইয়া গেছে।")
	// quit through the UI thread so tray/hook cleanup runs
	pPostMessageW.Call(hwndMain, wmCommand, menuExit, 0)
}

// uninstallAction: window/tray Uninstall — confirm, then cleanup
// in a goroutine (deleting ~1.6 GB must not freeze the window).
func uninstallAction() {
	proceed, keepModels := confirmUninstall()
	if !proceed {
		setStatus("Uninstall বাতিল", "কিছুই মুছা হয় নাই। Ready — "+keyName(settingHotBn)+" বাংলা / "+keyName(settingHotEn)+" English।")
		return
	}
	setStatus("Uninstall হইতেছে…", "একটু অপেক্ষা করো, সব মুছতেছি।")
	go performUninstall(keepModels, false)
}
