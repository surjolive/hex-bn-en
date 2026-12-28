//go:build windows

package main

// Hex Dictate — proper GUI software (no console window).
// Everything lives in the window: model download progress bar,
// বাংলা/English buttons, mic level, recording/transcribing status,
// last transcript, hotkey help, settings. Closing the window
// minimizes to the system tray; hotkeys keep working; real quit is
// tray right-click -> Exit.

import (
	_ "embed"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

//go:embed engine/transcribe-cli.exe
var engineExe []byte

// Bundled Bengali sample for the "Test করো" self-test (13s TTS,
// base64 in sample_data.go).
func sampleBnWavBytes() []byte {
	b, _ := base64.StdEncoding.DecodeString(sampleBnWavB64)
	return b
}

func ensureEngine(dir string) (string, error) {
	p := filepath.Join(dir, "transcribe-cli.exe")
	if st, err := os.Stat(p); err == nil && st.Size() == int64(len(engineExe)) {
		return p, nil
	}
	// Atomic extract: a half-written engine (killed mid-write,
	// antivirus scan) must never be executed.
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, engineExe, 0o755); err != nil {
		return p, err
	}
	if err := os.Rename(tmp, p); err != nil {
		// Old engine may be running/locked; keep tmp as fallback name
		alt := filepath.Join(dir, "transcribe-cli-new.exe")
		os.Rename(tmp, alt)
		logLine("ENGINE extract rename failed %v, using %s", err, alt)
		return alt, nil
	}
	logLine("ENGINE extracted %s (%d bytes)", p, len(engineExe))
	return p, nil
}

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

// ---------- Win32 plumbing (stdlib syscall only, no cgo) ----------

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	winmm    = syscall.NewLazyDLL("winmm.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")

	pRegisterClassExW              = user32.NewProc("RegisterClassExW")
	pCreateWindowExW               = user32.NewProc("CreateWindowExW")
	pDefWindowProcW                = user32.NewProc("DefWindowProcW")
	pGetMessageW                   = user32.NewProc("GetMessageW")
	pTranslateMessage              = user32.NewProc("TranslateMessage")
	pDispatchMessageW              = user32.NewProc("DispatchMessageW")
	pRegisterHotKey                = user32.NewProc("RegisterHotKey")
	pLoadIconW                     = user32.NewProc("LoadIconW")
	pLoadCursorW                   = user32.NewProc("LoadCursorW")
	pGetCursorPos                  = user32.NewProc("GetCursorPos")
	pCreatePopupMenu               = user32.NewProc("CreatePopupMenu")
	pAppendMenuW                   = user32.NewProc("AppendMenuW")
	pTrackPopupMenu                = user32.NewProc("TrackPopupMenu")
	pDestroyMenu                   = user32.NewProc("DestroyMenu")
	pSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	pGetForegroundWindow           = user32.NewProc("GetForegroundWindow")
	pGetWindowTextW                = user32.NewProc("GetWindowTextW")
	pPostQuitMessage               = user32.NewProc("PostQuitMessage")
	pPostMessageW                  = user32.NewProc("PostMessageW")
	pSendMessageW                  = user32.NewProc("SendMessageW")
	pShowWindow                    = user32.NewProc("ShowWindow")
	pSetWindowTextW                = user32.NewProc("SetWindowTextW")
	pSetWindowPos                  = user32.NewProc("SetWindowPos")
	pFindWindowW                   = user32.NewProc("FindWindowW")
	pMessageBoxW                   = user32.NewProc("MessageBoxW")
	pOpenClipboard                 = user32.NewProc("OpenClipboard")
	pCloseClipboard                = user32.NewProc("CloseClipboard")
	pEmptyClipboard                = user32.NewProc("EmptyClipboard")
	pGetClipboardData              = user32.NewProc("GetClipboardData")
	pSetClipboardData              = user32.NewProc("SetClipboardData")
	pSendInput                     = user32.NewProc("SendInput")
	pSetWindowsHookExW             = user32.NewProc("SetWindowsHookExW")
	pCallNextHookEx                = user32.NewProc("CallNextHookEx")
	pUnhookWindowsHookEx           = user32.NewProc("UnhookWindowsHookEx")
	pGetAsyncKeyState              = user32.NewProc("GetAsyncKeyState")
	pGetSystemMetrics              = user32.NewProc("GetSystemMetrics")
	pEnableWindow                  = user32.NewProc("EnableWindow")
	pSetTimer                      = user32.NewProc("SetTimer")
	pRedrawWindow                  = user32.NewProc("RedrawWindow")
	pSendMessageTimeoutW           = user32.NewProc("SendMessageTimeoutW")
	pSystemParametersInfoW         = user32.NewProc("SystemParametersInfoW")
	pSetScrollInfo                 = user32.NewProc("SetScrollInfo")
	pGetScrollInfo                 = user32.NewProc("GetScrollInfo")
	pMoveWindow                    = user32.NewProc("MoveWindow")
	pSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	pSetProcessDPIAware            = user32.NewProc("SetProcessDPIAware")

	pGetModuleHandleW           = kernel32.NewProc("GetModuleHandleW")
	pCreateMutexW               = kernel32.NewProc("CreateMutexW")
	pGetLastError               = kernel32.NewProc("GetLastError")
	pGlobalAlloc                = kernel32.NewProc("GlobalAlloc")
	pGlobalLock                 = kernel32.NewProc("GlobalLock")
	pGlobalUnlock               = kernel32.NewProc("GlobalUnlock")
	pGlobalSize                 = kernel32.NewProc("GlobalSize")
	pBeep                       = kernel32.NewProc("Beep")
	pOpenProcess                = kernel32.NewProc("OpenProcess")
	pTerminateProcess           = kernel32.NewProc("TerminateProcess")
	pQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")
	pWaitForSingleObject        = kernel32.NewProc("WaitForSingleObject")

	pWaveInOpen          = winmm.NewProc("waveInOpen")
	pWaveInPrepareHeader = winmm.NewProc("waveInPrepareHeader")
	pWaveInUnprepare     = winmm.NewProc("waveInUnprepareHeader")
	pWaveInAddBuffer     = winmm.NewProc("waveInAddBuffer")
	pWaveInStart         = winmm.NewProc("waveInStart")
	pWaveInStop          = winmm.NewProc("waveInStop")
	pWaveInReset         = winmm.NewProc("waveInReset")
	pWaveInClose         = winmm.NewProc("waveInClose")
	pWaveInGetNumDevs    = winmm.NewProc("waveInGetNumDevs")

	pShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")
	pShellExecuteW    = shell32.NewProc("ShellExecuteW")

	pCreateFontW        = gdi32.NewProc("CreateFontW")
	pCreateSolidBrush   = gdi32.NewProc("CreateSolidBrush")
	pSetBkMode          = gdi32.NewProc("SetBkMode")
	pSetTextColor       = gdi32.NewProc("SetTextColor")
	pCreateIconIndirect = user32.NewProc("CreateIconIndirect")
	pCreateBitmap       = gdi32.NewProc("CreateBitmap")

	pInitCommonControlsEx = comctl32.NewProc("InitCommonControlsEx")
)

const (
	wmDestroy        = 0x0002
	wmClose          = 0x0010
	wmCommand        = 0x0111
	wmHotkey         = 0x0312
	wmCtlColorStatic = 0x0138
	wmTray           = 0x8001 // WM_APP+1
	wmStatusUpdate   = 0x8002
	wmLevelUpdate    = 0x8003
	wmKeyEvent       = 0x8004
	wmShowWindow     = 0x8005
	wmQuitApp        = 0x8006
	wmTimer          = 0x0113
	wmVScroll        = 0x0115
	wmMouseWheel     = 0x020A
	wmSize           = 0x0005
	wsVScroll        = 0x00200000
	wmRButtonUp      = 0x0205
	wmLButtonUp      = 0x0202
	wmLButtonDblClk  = 0x0203

	wsPopup        = 0x80000000
	wsCaption      = 0x00C00000
	wsSysMenu      = 0x00080000
	wsMinimizeBox  = 0x00020000
	wsChild        = 0x40000000
	wsVisible      = 0x10000000
	wsBorder       = 0x00800000
	wsTabStop      = 0x00010000
	wsExTopmost    = 0x00000008
	wsExToolWindow = 0x00000080
	wsExNoActivate = 0x08000000

	swHide           = 0
	swShow           = 5
	swShowNoActivate = 4
	swRestore        = 9

	modAlt      = 0x0001
	modControl  = 0x0002
	modNoRepeat = 0x4000

	vkF9      = 0x78
	vkF10     = 0x79
	vkControl = 0x11
	vkMenu    = 0x12 // Alt

	hotBn    = 1
	hotEn    = 2
	hotBnAlt = 3
	hotEnAlt = 4

	idBtnBn        = 2001
	idBtnEn        = 2002
	idChkTopmost   = 2003
	idChkBeep      = 2004
	idBtnLog       = 2005
	idBtnHide      = 2006
	idChkAutostart = 2007
	idBtnDesktop   = 2008
	idBtnDlBn      = 2009
	idBtnDlEn      = 2010
	idBtnTest      = 2011
	idBtnCancel    = 2012
	idBtnMinimize  = 2013
	idBtnExit      = 2014
	idBtnHotBn     = 2015
	idBtnHotEn     = 2016
	idBtnMic       = 2017
	idBtnPause     = 2018
	idBtnRestart   = 2019
	idBtnUpdate    = 2020
	idBtnAbout     = 2021
	idBtnLogFolder = 2022
	idBtnModelDir  = 2023
	idBtnDelModels = 2024
	idBtnUninstall = 2025

	menuOpen      = 1000
	menuBn        = 1001
	menuEn        = 1002
	menuExit      = 1003
	menuPause     = 1004
	menuSettings  = 1005
	menuTest      = 1006
	menuRestart   = 1007
	menuUninstall = 1008
	menuMinimize  = 1009
	menuUpdate    = 1010
	menuAbout     = 1011

	cfUnicodeText = 13
	gmemMoveable  = 0x0002

	pbmSetPos   = 0x0402
	pbmSetRange = 0x0401

	bsAutoCheckBox = 0x0003
	bsPushButton   = 0x0000
	ssLeft         = 0x0000
	bmGetCheck     = 0x00F0
	bmSetCheck     = 0x00F1
)

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type msg struct {
	hwnd     uintptr
	message  uint32
	wParam   uintptr
	lParam   uintptr
	time     uint32
	ptX      int32
	ptY      int32
	lPrivate uint32
}

type notifyIconData struct {
	cbSize            uint32
	hWnd              uintptr
	uID               uint32
	uFlags            uint32
	uCallbackMessage  uint32
	hIcon             uintptr
	szTip             [128]uint16
	dwState           uint32
	dwStateMask       uint32
	szInfo            [256]uint16
	uTimeoutOrVersion uint32
	szInfoTitle       [64]uint16
	dwInfoFlags       uint32
	guidItem          [16]byte
	hBalloonIcon      uintptr
}

type waveFormatEx struct {
	wFormatTag      uint16
	nChannels       uint16
	nSamplesPerSec  uint32
	nAvgBytesPerSec uint32
	nBlockAlign     uint16
	wBitsPerSample  uint16
	cbSize          uint16
}

type waveHdr struct {
	lpData          *byte
	dwBufferLength  uint32
	dwBytesRecorded uint32
	dwUser          uintptr
	dwFlags         uint32
	dwLoops         uint32
	lpNext          uintptr
	reserved        uintptr
}

type kbdHookStruct struct {
	vkCode      uint32
	scanCode    uint32
	flags       uint32
	time        uint32
	dwExtraInfo uintptr
}

func u16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func copyUTF16(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	copy(dst, u)
}

// ---------- settings (ini in app dir) ----------

var (
	settingTopmost      = true
	settingBeep         = true
	settingAutostart    = true // default ON (Boss: automatic run)
	settingFirstRunDone = false
	settingHotBn        = 0x78 // F9
	settingHotEn        = 0x79 // F10
	settingMic          = -1   // -1 = Windows default mic
	settingPaused       = false
)

func loadSettings() {
	data, err := os.ReadFile(filepath.Join(appDir(), "settings.ini"))
	if err != nil {
		return
	}
	for _, l := range strings.Split(string(data), "\n") {
		kv := strings.SplitN(strings.TrimSpace(l), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "topmost":
			settingTopmost = kv[1] == "1"
		case "beep":
			settingBeep = kv[1] == "1"
		case "autostart":
			settingAutostart = kv[1] == "1"
		case "firstrun":
			settingFirstRunDone = kv[1] == "1"
		case "hotbn":
			fmt.Sscanf(kv[1], "%d", &settingHotBn)
			if !validHotkey("bn", settingHotBn) {
				settingHotBn = 0x78
			}
		case "hoten":
			fmt.Sscanf(kv[1], "%d", &settingHotEn)
			if !validHotkey("en", settingHotEn) {
				settingHotEn = 0x79
			}
		case "mic":
			fmt.Sscanf(kv[1], "%d", &settingMic)
		case "paused":
			settingPaused = kv[1] == "1"
		}
	}
}

func saveSettings() {
	b := func(v bool) string {
		if v {
			return "1"
		}
		return "0"
	}
	os.WriteFile(filepath.Join(appDir(), "settings.ini"),
		[]byte("topmost="+b(settingTopmost)+"\nbeep="+b(settingBeep)+
			"\nautostart="+b(settingAutostart)+"\nfirstrun="+b(settingFirstRunDone)+
			fmt.Sprintf("\nhotbn=%d\nhoten=%d\nmic=%d\npaused=%s\n",
				settingHotBn, settingHotEn, settingMic, b(settingPaused))), 0o644)
}

func beep(freq, ms uintptr) {
	if settingBeep {
		go pBeep.Call(freq, ms)
	}
}

// ---------- GUI state ----------

var lastLevelPost atomic.Int64

var (
	hwndMain      uintptr
	hStatus       uintptr
	hDetail       uintptr
	hProgress     uintptr
	hLevel        uintptr
	hTranscript   uintptr
	hBtnBn        uintptr
	hBtnEn        uintptr
	hChkTopmost   uintptr
	hChkBeep      uintptr
	hChkAutostart uintptr
	hModelBn      uintptr
	hModelEn      uintptr
	hBtnDlBn      uintptr
	hBtnDlEn      uintptr
	hBtnCancel    uintptr
	hIconApp      uintptr
	hookHandle    uintptr
	quitting      bool
	demoMode      bool

	uiMu          sync.Mutex
	uiTitle       = "চালু হচ্ছে…"
	uiDetail      = ""
	uiTranscript  = "শেষ লেখা এখানে দেখাবে।"
	uiProgressPct = -1.0
	uiLevel       = 0.0
)

func postUI(message uint32) {
	if hwndMain != 0 {
		pPostMessageW.Call(hwndMain, uintptr(message), 0, 0)
	}
}

func installStatusHooks() {
	statusFn = func(title, detail string) {
		uiMu.Lock()
		uiTitle, uiDetail = title, detail
		uiMu.Unlock()
		postUI(wmStatusUpdate)
	}
	levelFn = func(rms float64) {
		uiMu.Lock()
		uiLevel = rms
		uiMu.Unlock()
		// Coalesce: mic chunks arrive every ~100ms; never flood the
		// UI message queue (a flooded queue looks like Not Responding
		// and can get the keyboard hook killed by Windows).
		now := time.Now().UnixMilli()
		if now-lastLevelPost.Load() >= 80 {
			lastLevelPost.Store(now)
			postUI(wmLevelUpdate)
		}
	}
	progressFn = func(pct float64) {
		uiMu.Lock()
		uiProgressPct = pct
		uiMu.Unlock()
		postUI(wmStatusUpdate)
	}
	transcriptFn = func(text string) {
		uiMu.Lock()
		uiTranscript = text
		uiMu.Unlock()
		postUI(wmStatusUpdate)
	}
}

func refreshUI() {
	uiMu.Lock()
	title, detail, tr, pct := uiTitle, uiDetail, uiTranscript, uiProgressPct
	uiMu.Unlock()
	pSetWindowTextW.Call(hStatus, uintptr(unsafe.Pointer(u16(title))))
	pSetWindowTextW.Call(hDetail, uintptr(unsafe.Pointer(u16(detail))))
	pSetWindowTextW.Call(hTranscript, uintptr(unsafe.Pointer(u16("শেষ লেখা: "+tr))))
	if pct < 0 {
		pShowWindow.Call(hProgress, swHide)
	} else {
		pShowWindow.Call(hProgress, swShowNoActivate)
		pSendMessageW.Call(hProgress, pbmSetPos, uintptr(int(pct)), 0)
	}
	trayTip("Hex Dictate v" + appVersion + " — " + title)
	refreshModels()
	if hBtnCancel != 0 {
		// TryLock: the UI thread must NEVER wait on a worker.
		active := true
		if mu.TryLock() {
			active = busy || recording || starting
			mu.Unlock()
		}
		if active {
			pEnableWindow.Call(hBtnCancel, 1)
		} else {
			pEnableWindow.Call(hBtnCancel, 0)
		}
	}
}

// demoModelOverride: -1 = real check, 0 = force not available,
// 1 = force available (screenshots/tests).
var demoModelBn, demoModelEn = -1, -1

// Model availability is checked ONLY in a background goroutine
// (stat + 4-byte magic read of an 850 MB file can stall on a slow or
// antivirus-scanned disk). The UI thread reads these atomics, so
// painting/status refresh can never block on disk IO.
var modelAvailBn, modelAvailEn atomic.Bool
var modelCheckOnce sync.Once

func modelAvailable(lang string) bool {
	if lang == "bn" && demoModelBn >= 0 {
		return demoModelBn == 1
	}
	if lang == "en" && demoModelEn >= 0 {
		return demoModelEn == 1
	}
	if lang == "bn" {
		return modelAvailBn.Load()
	}
	return modelAvailEn.Load()
}

// refreshModelCacheNow does the real disk check. Background only.
func refreshModelCacheNow() {
	dir := appDir()
	_, bn := modelPresent(dir, models["bn"])
	_, en := modelPresent(dir, models["en"])
	modelAvailBn.Store(bn)
	modelAvailEn.Store(en)
}

func startModelChecker() {
	modelCheckOnce.Do(func() {
		safeGo("worker", func() {
			for {
				refreshModelCacheNow()
				postUI(wmStatusUpdate)
				time.Sleep(3 * time.Second)
			}
		})
	})
}

// invalidateModelCache: re-check soon, in the background.
func invalidateModelCache() {
	safeGo("worker", func() {
		refreshModelCacheNow()
		postUI(wmStatusUpdate)
	})
}

// refreshModels shows, for each model, "Available আছে ✓" or
// "Available নাই" + a Download button (disabled once ready).
// Reads only the atomic cache — zero disk IO on the UI thread.
func refreshModels() {
	if hModelBn == 0 {
		return
	}
	row := func(hLabel, hBtn uintptr, lang, name string) {
		if modelAvailable(lang) {
			pSetWindowTextW.Call(hLabel, uintptr(unsafe.Pointer(u16(name+" model: Available আছে ✓ (ready)"))))
			pSetWindowTextW.Call(hBtn, uintptr(unsafe.Pointer(u16("Ready ✓"))))
			pEnableWindow.Call(hBtn, 0)
		} else {
			pSetWindowTextW.Call(hLabel, uintptr(unsafe.Pointer(u16(name+" model: Available নাই — download লাগবে"))))
			pSetWindowTextW.Call(hBtn, uintptr(unsafe.Pointer(u16("Download করো"))))
			pEnableWindow.Call(hBtn, 1)
		}
	}
	row(hModelBn, hBtnDlBn, "bn", "বাংলা")
	row(hModelEn, hBtnDlEn, "en", "English")
}

// downloadModelBtn: window Download button for one model.
func downloadModelBtn(lang string) {
	mu.Lock()
	if busy || recording {
		mu.Unlock()
		beep(300, 120)
		return
	}
	busy = true
	mu.Unlock()
	safeGo("worker", func() {
		ctx := registerCancel("model download " + lang)
		defer clearCancel()
		defer func() {
			mu.Lock()
			busy = false
			mu.Unlock()
			invalidateModelCache()
			postUI(wmStatusUpdate)
		}()
		if _, err := ensureModelCtx(ctx, appDir(), models[lang]); err != nil {
			setStatus("Model download হইলো না", err.Error()+" — internet দেখে আবার Download চাপো।")
			setProgress(-1)
			beep(250, 350)
			return
		}
		setStatus(models[lang].name+" model Available আছে ✓",
			"Ready — F9 বাংলা / F10 English। Cursor যেখানে, লেখা সেখানে।")
		beep(990, 100)
	})
}

func refreshLevel() {
	uiMu.Lock()
	lv := uiLevel
	uiMu.Unlock()
	v := int(lv * 300) // speech RMS ~0.05-0.3 -> bar 15-90
	if v > 100 {
		v = 100
	}
	pSendMessageW.Call(hLevel, pbmSetPos, uintptr(v), 0)
}

func redrawAll() {
	if hwndMain != 0 {
		// RDW_INVALIDATE|RDW_ALLCHILDREN|RDW_UPDATENOW|RDW_ERASE
		pRedrawWindow.Call(hwndMain, 0, 0, 0x0001|0x0080|0x0100|0x0004)
	}
}

func showMainWindow() {
	pShowWindow.Call(hwndMain, swShow)
	pSetForegroundWindow.Call(hwndMain)
	redrawAll()
}

func hideToTray(balloon bool) {
	pShowWindow.Call(hwndMain, swHide)
	if balloon {
		trayBalloon("Hex Dictate tray-তে চলতেছে। F9 বাংলা / F10 English — cursor যেখানে, লেখা সেখানে। বন্ধ করতে tray icon-এ right-click → Exit।")
	}
}

// ---------- dictation state ----------

var (
	mu                 sync.Mutex
	recording          bool
	starting           bool // mic opening in a worker goroutine
	pendingStop        bool // key released while mic was opening
	discardRec         bool // Cancel pressed while recording
	busy               bool // transcribing or downloading
	recLang            string
	startedByThisPress bool
	pressTime          time.Time
	recSince           time.Time
	keyDownState       = map[string]bool{}
	session            int
)

const maxSeconds = 120

type recSession struct {
	h        uintptr
	rate     int
	channels int
	hdrs     []waveHdr
	bufs     [][]byte
	done     chan struct{}
	pcmMu    sync.Mutex
	pcm      []byte
	maxRMS   float64
	stopped  bool
	noFrames bool
}

var curRec *recSession

func tryOpenMic() (*recSession, int) {
	formats := []struct{ rate, ch int }{{16000, 1}, {44100, 1}, {48000, 1}, {44100, 2}, {48000, 2}}
	lastErr := 0
	for _, f := range formats {
		format := waveFormatEx{
			wFormatTag: 1, nChannels: uint16(f.ch), nSamplesPerSec: uint32(f.rate),
			nAvgBytesPerSec: uint32(f.rate * f.ch * 2), nBlockAlign: uint16(f.ch * 2), wBitsPerSample: 16,
		}
		var h uintptr
		r, _, _ := pWaveInOpen.Call(
			uintptr(unsafe.Pointer(&h)), micDeviceID(),
			uintptr(unsafe.Pointer(&format)), 0, 0, 0)
		if r != 0 && settingMic >= 0 {
			// chosen mic gone/busy: fall back to Windows default
			logLine("MIC chosen device %d failed code=%d, trying default", settingMic, r)
			r, _, _ = pWaveInOpen.Call(
				uintptr(unsafe.Pointer(&h)), uintptr(0xFFFFFFFF),
				uintptr(unsafe.Pointer(&format)), 0, 0, 0)
		}
		if r == 0 {
			logLine("MIC opened rate=%d ch=%d", f.rate, f.ch)
			return &recSession{h: h, rate: f.rate, channels: f.ch, done: make(chan struct{})}, 0
		}
		lastErr = int(r)
		logLine("MIC open failed rate=%d ch=%d code=%d", f.rate, f.ch, r)
	}
	return nil, lastErr
}

func (s *recSession) collectLoop() {
	const whdrDone = 0x00000001
	for {
		select {
		case <-s.done:
			return
		default:
		}
		progressed := false
		for i := range s.hdrs {
			if s.hdrs[i].dwFlags&whdrDone != 0 {
				n := int(s.hdrs[i].dwBytesRecorded)
				if n > 0 {
					chunk := make([]byte, n)
					copy(chunk, s.bufs[i][:n])
					s.pcmMu.Lock()
					s.pcm = append(s.pcm, chunk...)
					if r := rmsLevel(chunk); r > s.maxRMS {
						s.maxRMS = r
					}
					s.pcmMu.Unlock()
					setLevel(rmsLevel(chunk))
				}
				s.hdrs[i].dwBytesRecorded = 0
				s.hdrs[i].dwFlags &^= whdrDone
				s.muStopped(func() bool { return !s.stopped }, func() {
					pWaveInAddBuffer.Call(s.h, uintptr(unsafe.Pointer(&s.hdrs[i])), unsafe.Sizeof(s.hdrs[i]))
				})
				progressed = true
			}
		}
		if !progressed {
			time.Sleep(15 * time.Millisecond)
		}
	}
}

func (s *recSession) muStopped(cond func() bool, fn func()) {
	s.pcmMu.Lock()
	defer s.pcmMu.Unlock()
	if cond() {
		fn()
	}
}

// startRecording is UI-thread safe: it only flips state and spawns
// a worker. Mic opening (waveInOpen) can block for seconds with a
// slow driver/permission prompt — doing it on the UI thread froze
// the window ("Not Responding") and got the keyboard hook killed.
func startRecording(lang string, byPress bool) {
	mu.Lock()
	if recording || starting || busy {
		b := busy
		mu.Unlock()
		beep(300, 120)
		if b {
			setStatus("একটু অপেক্ষা করো…", "আগের কাজ শেষ হইতেছে (download / লেখা বানানো)। চাইলে Cancel চাপো।")
		}
		return
	}
	starting = true
	pendingStop = false
	discardRec = false
	recLang = lang
	startedByThisPress = byPress
	pressTime = time.Now()
	mu.Unlock()
	setStatus("মাইক খুলতেছি…", models[lang].name+" — এক সেকেন্ড।")
	go doStartRecording(lang, byPress)
}

func doStartRecording(lang string, byPress bool) {
	devs, _, _ := pWaveInGetNumDevs.Call()
	logLine("MIC devices=%d", devs)
	rec, errCode := tryOpenMic()
	if rec == nil {
		mu.Lock()
		starting = false
		mu.Unlock()
		setStatus("মাইক খুলতে পারলাম না!",
			"Windows Settings → Privacy & security → Microphone → অনুমতি ON করো। তারপর আবার F9 চাপো।")
		logLine("MIC FAILED code=%d devices=%d", errCode, devs)
		beep(250, 350)
		postUI(wmShowWindow)
		return
	}
	// 8 buffers x 100ms, polled — level meter + no lost audio
	bufSize := rec.rate * rec.channels * 2 / 10
	rec.bufs = make([][]byte, 8)
	rec.hdrs = make([]waveHdr, 8)
	for i := range rec.bufs {
		rec.bufs[i] = make([]byte, bufSize)
		rec.hdrs[i] = waveHdr{lpData: &rec.bufs[i][0], dwBufferLength: uint32(bufSize)}
		pWaveInPrepareHeader.Call(rec.h, uintptr(unsafe.Pointer(&rec.hdrs[i])), unsafe.Sizeof(rec.hdrs[i]))
		pWaveInAddBuffer.Call(rec.h, uintptr(unsafe.Pointer(&rec.hdrs[i])), unsafe.Sizeof(rec.hdrs[i]))
	}
	pWaveInStart.Call(rec.h)
	go rec.collectLoop()

	mu.Lock()
	starting = false
	recording = true
	recLang = lang
	startedByThisPress = byPress
	recSince = time.Now()
	curRec = rec
	session++
	mySession := session
	stopNow := pendingStop
	pendingStop = false
	mu.Unlock()

	name := models[lang].name
	key := "F9"
	if lang == "en" {
		key = "F10"
	}
	setStatus("Recording… "+name+" বলো",
		"শেষ হলে "+key+" ছেড়ে দাও (চেপে ধরে থাকলে) অথবা আবার "+key+" চাপো। নিচের bar নড়লে বুঝবা শোনা যাচ্ছে। সর্বোচ্চ 2 মিনিট।")
	logLine("REC start lang=%s byPress=%v", lang, byPress)
	beep(880, 120)
	if hwndMain != 0 {
		pShowWindow.Call(hwndMain, swShowNoActivate)
	}
	if stopNow {
		logLine("REC pendingStop: key released while mic opening")
		stopRecording()
		return
	}
	// Mic watchdog: no audio frames at all = permission/device problem.
	safeGo("worker", func() {
		time.Sleep(1800 * time.Millisecond)
		mu.Lock()
		still := recording && session == mySession
		mu.Unlock()
		if !still {
			return
		}
		rec.pcmMu.Lock()
		n := len(rec.pcm)
		rec.pcmMu.Unlock()
		if n == 0 {
			rec.noFrames = true
			logLine("MIC watchdog: 0 frames after 1.8s")
			setStatus("মাইক থেকে কোনো শব্দ আসতেছে না!",
				"Mic permission/device দেখো: Settings → Privacy & security → Microphone ON। তারপর আবার F9 চাপো।")
			beep(250, 350)
			stopRecording()
		}
	})
	safeGo("worker", func() {
		time.Sleep((maxSeconds - 2) * time.Second)
		mu.Lock()
		still := recording && session == mySession
		mu.Unlock()
		if still {
			setStatus("2 মিনিট হইয়া গেছে", "লেখা বানাইতেছি…")
			stopRecording()
		}
	})
}

// stopRecording is UI-thread safe: state flip + worker goroutine.
// The old build slept 300ms and called waveInReset/Close on the UI
// thread — enough to stall the message pump and the keyboard hook.
func stopRecording() {
	mu.Lock()
	if !recording {
		mu.Unlock()
		return
	}
	recording = false
	startedByThisPress = false
	busy = true
	rec := curRec
	lang := recLang
	discard := discardRec
	discardRec = false
	mu.Unlock()
	setStatus("শুনছি, লেখা বানাচ্ছি…", "একটু অপেক্ষা করো — window আটকাবে না।")
	go doStopRecording(rec, lang, discard)
}

func doStopRecording(rec *recSession, lang string, discard bool) {
	pWaveInStop.Call(rec.h)
	time.Sleep(250 * time.Millisecond)
	rec.pcmMu.Lock()
	rec.stopped = true
	rec.pcmMu.Unlock()
	close(rec.done)
	time.Sleep(50 * time.Millisecond)
	const whdrDone = 0x00000001
	for i := range rec.hdrs {
		if rec.hdrs[i].dwFlags&whdrDone != 0 && rec.hdrs[i].dwBytesRecorded > 0 {
			n := int(rec.hdrs[i].dwBytesRecorded)
			rec.pcmMu.Lock()
			rec.pcm = append(rec.pcm, rec.bufs[i][:n]...)
			if r := rmsLevel(rec.bufs[i][:n]); r > rec.maxRMS {
				rec.maxRMS = r
			}
			rec.pcmMu.Unlock()
		}
	}
	pWaveInReset.Call(rec.h)
	for i := range rec.hdrs {
		pWaveInUnprepare.Call(rec.h, uintptr(unsafe.Pointer(&rec.hdrs[i])), unsafe.Sizeof(rec.hdrs[i]))
	}
	pWaveInClose.Call(rec.h)
	setLevel(0)
	beep(660, 120)
	pcm := rec.pcm
	secs := float64(len(pcm)) / float64(rec.rate*rec.channels*2)
	logLine("REC stop lang=%s secs=%.1f maxRMS=%.4f bytes=%d discard=%v noFrames=%v",
		lang, secs, rec.maxRMS, len(pcm), discard, rec.noFrames)
	if discard {
		mu.Lock()
		busy = false
		mu.Unlock()
		setStatus("বাতিল হইছে", "Ready — F9 বাংলা / F10 English।")
		postUI(wmStatusUpdate)
		return
	}
	if rec.noFrames {
		mu.Lock()
		busy = false
		mu.Unlock()
		postUI(wmStatusUpdate)
		return // watchdog already showed the mic error
	}
	processRecording(lang, pcm, rec.rate, rec.channels, secs, rec.maxRMS)
}

func processRecording(lang string, pcm []byte, rate, channels int, secs, maxRMS float64) {
	ctx := registerCancel("transcription " + lang)
	defer clearCancel()
	defer func() {
		mu.Lock()
		busy = false
		mu.Unlock()
		invalidateModelCache()
		postUI(wmStatusUpdate)
	}()
	ready := func() {
		setStatus("Ready — F9 বাংলা / F10 English",
			"Cursor যেখানে রাখবা লেখা সেখানে বসবে। F9 চেপে ধরে বলো, ছেড়ে দিলেই লেখা।")
	}
	if secs < 0.4 {
		setStatus("কিছু শোনা যায় নাই", "খুব ছোট হইছে। F9 চেপে ধরে পুরা কথাটা বলো, তারপর ছাড়ো।")
		beep(400, 150)
		time.Sleep(120 * time.Millisecond)
		beep(400, 150)
		return
	}
	if maxRMS < 0.008 {
		setStatus("মাইক থেকে শব্দ আসে নাই!",
			"Mic mute আছে নাকি দেখো। Settings → Privacy → Microphone অনুমতি ON করো। Bar নড়া উচিত বলার সময়।")
		logLine("REC silent maxRMS=%.5f", maxRMS)
		beep(250, 350)
		showMainWindow()
		return
	}
	setStatus("লেখা বানাচ্ছি…", fmt.Sprintf("%.1f সেকেন্ডের কথা শুনছি, একটু অপেক্ষা করো।", secs))
	dir := appDir()
	engine, err := enginePath(dir)
	if err != nil {
		setStatus("Error হইছে", err.Error())
		logLine("ENGINE error %v", err)
		beep(250, 350)
		return
	}
	m := models[lang]
	modelPath, err := ensureModelCtx(ctx, dir, m) // visible download if needed
	if err != nil {
		setStatus("Model download হইলো না", err.Error()+" — internet দেখে আবার চেষ্টা করো।")
		logLine("MODEL error %v", err)
		setProgress(-1)
		beep(250, 350)
		showMainWindow()
		return
	}
	wav := filepath.Join(dir, "dictate-16k.wav")
	if err := writeFloatWAVSamples(wav, pcm16To16kMono(pcm, rate, channels)); err != nil {
		setStatus("Error হইছে", err.Error())
		beep(250, 350)
		return
	}
	start := time.Now()
	timeout := 90*time.Second + time.Duration(secs*15)*time.Second
	if timeout > 7*time.Minute {
		timeout = 7 * time.Minute
	}
	setStatus("Model load হচ্ছে… লেখা বানাচ্ছি…",
		fmt.Sprintf("%.1f সেকেন্ডের কথা। প্রথমবার একটু সময় লাগতে পারে — timer চলতেছে, window আটকাবে না।", secs))
	text, err := transcribeCtx(ctx, engine, modelPath, m, wav, timeout,
		func(elapsed time.Duration) {
			setStatus(fmt.Sprintf("লেখা বানাচ্ছি… %d সেকেন্ড", int(elapsed.Seconds())),
				"অপেক্ষা করো, অথবা Cancel চাপো। Cursor যেখানে ছিল লেখা সেখানেই বসবে।")
		})
	if err != nil {
		if ctx.Err() != nil {
			setStatus("বাতিল হইছে", "Ready — F9 বাংলা / F10 English।")
		} else {
			setStatus("লেখা বানানো গেল না", err.Error())
			postUI(wmShowWindow)
		}
		logLine("TRANSCRIBE error %v", err)
		beep(250, 350)
		return
	}
	logLine("TRANSCRIPT lang=%s %.1fs %q", lang, time.Since(start).Seconds(), text)
	if text == "" {
		// e.g. "hello" spoken in Bengali mode: try the other model
		other := "en"
		if lang == "en" {
			other = "bn"
		}
		if _, ok := modelPresent(dir, models[other]); ok {
			setStatus("ওই ভাষায় বুঝি নাই, অন্য ভাষায় চেষ্টা করতেছি…", "")
			if t2, err2 := transcribeCtx(ctx, engine, filepath.Join(dir, "models", models[other].file), models[other], wav, 3*time.Minute, nil); err2 == nil && t2 != "" {
				text = t2
				logLine("TRANSCRIPT fallback %s %q", other, text)
			}
		}
	}
	if text == "" {
		setStatus("কিছু বুঝা যায় নাই, আবার বলো",
			"বাংলা হইলে F9, English হইলে F10। পরিষ্কার করে, একটু জোরে বলো।")
		beep(400, 150)
		time.Sleep(120 * time.Millisecond)
		beep(400, 150)
		return
	}
	setTranscript(text)
	fg := foregroundTitle()
	logLine("PASTE target=%q text=%q", fg, text)
	if err := pasteText(text + " "); err != nil {
		setClipboard(text + " ")
		setStatus("লেখা তৈরি — Ctrl+V চাপো", text)
		beep(990, 100)
		return
	}
	setStatus("লেখা বসানো হইছে!", text+"  (না বসলে Ctrl+V চাপো)")
	beep(990, 90)
	time.Sleep(110 * time.Millisecond)
	beep(1320, 110)
	_ = ready
}

func foregroundTitle() string {
	h, _, _ := pGetForegroundWindow.Call()
	if h == 0 {
		return ""
	}
	buf := make([]uint16, 256)
	n, _, _ := pGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), 256)
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

// keyEvent is called (on the UI thread) for hotkey down/up.
func keyEvent(lang string, down bool) {
	if settingPaused && down {
		beep(300, 120)
		setStatus("Hotkey pause আছে", "Resume চাপলে আবার চলবে (window বা tray থেকে)।")
		return
	}
	mu.Lock()
	if down {
		if keyDownState[lang] { // auto-repeat while held
			mu.Unlock()
			return
		}
		keyDownState[lang] = true
	} else {
		keyDownState[lang] = false
	}
	held := time.Since(pressTime).Milliseconds()
	if starting && !down {
		// Released while mic still opening: hold = stop when ready,
		// quick tap = keep recording (toggle).
		if held >= holdThresholdMs {
			pendingStop = true
		}
		pd := pendingStop
		mu.Unlock()
		logLine("KEY lang=%s up while starting heldMs=%d pendingStop=%v", lang, held, pd)
		return
	}
	if starting && down {
		mu.Unlock()
		return
	}
	act := decideKey(recording, startedByThisPress, busy, down, held)
	isRec, isBusy := recording, busy
	mu.Unlock()
	logLine("KEY lang=%s down=%v heldMs=%d recording=%v busy=%v action=%d", lang, down, held, isRec, isBusy, act)
	switch act {
	case actStart:
		startRecording(lang, true)
	case actStop:
		stopRecording()
	case actKeepRecording:
		mu.Lock()
		startedByThisPress = false
		mu.Unlock()
		key := "F9"
		if recLang == "en" {
			key = "F10"
		}
		setStatus("Recording… বলতে থাকো", "শেষ হলে আবার "+key+" চাপো, লেখা cursor-এ বসবে।")
	case actBusy:
		beep(300, 120)
	}
}

// buttonToggle: clicking বাংলা/English buttons = tap toggle.
func buttonToggle(lang string) {
	mu.Lock()
	isRec, isBusy := recording, busy || starting
	mu.Unlock()
	if isBusy {
		beep(300, 120)
		return
	}
	if isRec {
		stopRecording()
	} else {
		startRecording(lang, false)
	}
}

// ---------- keyboard hook (hold + tap, key-up detection) ----------

var hookCbOnce sync.Once
var hookCb uintptr

func hookCallback() uintptr {
	hookCbOnce.Do(func() { hookCb = syscall.NewCallback(hookProc) })
	return hookCb
}

func hookProc(code int32, wParam, lParam uintptr) uintptr {
	if code >= 0 && lParam != 0 {
		ks := (*kbdHookStruct)(unsafe.Pointer(lParam))
		down := wParam == 0x0100 || wParam == 0x0104 // WM_KEYDOWN / WM_SYSKEYDOWN
		up := wParam == 0x0101 || wParam == 0x0105
		if down || up {
			lang := ""
			switch ks.vkCode {
			case uint32(settingHotBn):
				lang = "bn"
			case uint32(settingHotEn):
				lang = "en"
			case 'B', 'E':
				ctrl, _, _ := pGetAsyncKeyState.Call(vkControl)
				alt, _, _ := pGetAsyncKeyState.Call(vkMenu)
				if ctrl&0x8000 != 0 && alt&0x8000 != 0 {
					if ks.vkCode == 'B' {
						lang = "bn"
					} else {
						lang = "en"
					}
				}
			}
			if lang != "" && hwndMain != 0 {
				l := uintptr(1)
				if lang == "en" {
					l = 2
				}
				d := uintptr(0)
				if down {
					d = 1
				}
				pPostMessageW.Call(hwndMain, wmKeyEvent, l, d)
				return 1 // swallow: F10 would open app menus
			}
		}
	}
	r, _, _ := pCallNextHookEx.Call(hookHandle, uintptr(code), wParam, lParam)
	return r
}

// ---------- clipboard + paste ----------

func getClipboard() (string, bool) {
	if r, _, _ := pOpenClipboard.Call(0); r == 0 {
		return "", false
	}
	defer pCloseClipboard.Call()
	h, _, _ := pGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", false
	}
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 {
		return "", false
	}
	defer pGlobalUnlock.Call(h)
	size, _, _ := pGlobalSize.Call(h)
	u := unsafe.Slice((*uint16)(unsafe.Pointer(p)), int(size)/2)
	return syscall.UTF16ToString(u), true
}

func setClipboard(text string) bool {
	u, err := syscall.UTF16FromString(text)
	if err != nil {
		return false
	}
	for i := 0; i < 5; i++ {
		if r, _, _ := pOpenClipboard.Call(0); r != 0 {
			defer pCloseClipboard.Call()
			pEmptyClipboard.Call()
			h, _, _ := pGlobalAlloc.Call(gmemMoveable, uintptr(len(u)*2))
			if h == 0 {
				return false
			}
			p, _, _ := pGlobalLock.Call(h)
			if p == 0 {
				return false
			}
			copy(unsafe.Slice((*uint16)(unsafe.Pointer(p)), len(u)), u)
			pGlobalUnlock.Call(h)
			r2, _, _ := pSetClipboardData.Call(cfUnicodeText, h)
			return r2 != 0
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

func pasteText(text string) error {
	old, hadOld := getClipboard()
	if !setClipboard(text) {
		return fmt.Errorf("clipboard busy")
	}
	time.Sleep(80 * time.Millisecond)
	sendCtrlV()
	time.Sleep(500 * time.Millisecond)
	if hadOld && old != text {
		setClipboard(old)
	}
	return nil
}

func sendCtrlV() {
	const inputKeyboard = 1
	const keyUp = 0x0002
	keys := []struct {
		vk    uint16
		flags uint32
	}{{0x11, 0}, {0x56, 0}, {0x56, keyUp}, {0x11, keyUp}}
	buf := make([]byte, 40*len(keys))
	for i, k := range keys {
		o := i * 40
		*(*uint32)(unsafe.Pointer(&buf[o])) = inputKeyboard
		*(*uint16)(unsafe.Pointer(&buf[o+8])) = k.vk
		*(*uint32)(unsafe.Pointer(&buf[o+12])) = k.flags
	}
	pSendInput.Call(uintptr(len(keys)), uintptr(unsafe.Pointer(&buf[0])), 40)
}

// ---------- self-test + cancel ----------

// cancelCurrent: Cancel button. Recording -> discard; heavy job ->
// context cancel (download/engine killed), app returns to Ready.
func cancelCurrent() {
	mu.Lock()
	if recording || starting {
		discardRec = true
		pendingStop = true
		rec := recording
		mu.Unlock()
		if rec {
			stopRecording()
		}
		setStatus("বাতিল হইছে", "Ready — F9 বাংলা / F10 English।")
		return
	}
	mu.Unlock()
	if what := cancelBusy(); what != "" {
		setStatus("বাতিল করতেছি…", what+" থামাইতেছি, এক সেকেন্ড।")
	} else {
		setStatus("Ready — F9 বাংলা / F10 English", "বাতিল করার মতো কিছু চলতেছে না।")
	}
}

// selfTest: "Test করো" — mic, models (size+magic+full SHA), engine
// probe, sample transcription. Each step pass/fail in Bengali, all
// in a worker goroutine, cancellable, window stays responsive.
func selfTest() {
	mu.Lock()
	if busy || recording || starting {
		mu.Unlock()
		beep(300, 120)
		return
	}
	busy = true
	mu.Unlock()
	safeGo("worker", func() {
		ctx := registerCancel("self-test")
		defer clearCancel()
		defer func() {
			mu.Lock()
			busy = false
			mu.Unlock()
			invalidateModelCache()
			postUI(wmStatusUpdate)
		}()
		var lines []string
		report := func(line string) {
			lines = append(lines, line)
			setTranscript(strings.Join(lines, "\n"))
			logLine("SELFTEST %s", line)
		}
		setStatus("Test চলতেছে…", "Mic, model, engine — সব যাচাই হইতেছে। বলতে থাকো যখন mic test হবে।")
		setTranscript("Test শুরু…")
		dir := appDir()

		// 1) Mic: 2 seconds, level must move / frames must arrive
		report("১) মাইক test: 2 সেকেন্ড বলো…")
		if rec, code := tryOpenMic(); rec == nil {
			report(fmt.Sprintf("১) মাইক: ✗ খুলতে পারলাম না (code %d) — Settings → Privacy → Microphone ON করো", code))
		} else {
			bufSize := rec.rate * rec.channels * 2 / 10
			rec.bufs = make([][]byte, 8)
			rec.hdrs = make([]waveHdr, 8)
			for i := range rec.bufs {
				rec.bufs[i] = make([]byte, bufSize)
				rec.hdrs[i] = waveHdr{lpData: &rec.bufs[i][0], dwBufferLength: uint32(bufSize)}
				pWaveInPrepareHeader.Call(rec.h, uintptr(unsafe.Pointer(&rec.hdrs[i])), unsafe.Sizeof(rec.hdrs[i]))
				pWaveInAddBuffer.Call(rec.h, uintptr(unsafe.Pointer(&rec.hdrs[i])), unsafe.Sizeof(rec.hdrs[i]))
			}
			pWaveInStart.Call(rec.h)
			go rec.collectLoop()
			time.Sleep(2 * time.Second)
			pWaveInStop.Call(rec.h)
			time.Sleep(200 * time.Millisecond)
			rec.pcmMu.Lock()
			rec.stopped = true
			n, rms := len(rec.pcm), rec.maxRMS
			rec.pcmMu.Unlock()
			close(rec.done)
			time.Sleep(50 * time.Millisecond)
			pWaveInReset.Call(rec.h)
			for i := range rec.hdrs {
				pWaveInUnprepare.Call(rec.h, uintptr(unsafe.Pointer(&rec.hdrs[i])), unsafe.Sizeof(rec.hdrs[i]))
			}
			pWaveInClose.Call(rec.h)
			setLevel(0)
			switch {
			case n == 0:
				report("১) মাইক: ✗ কোনো শব্দ আসে নাই — permission/device দেখো")
			case rms < 0.008:
				report(fmt.Sprintf("১) মাইক: △ শব্দ খুব আস্তে (level %.3f) — mic কাছে নিয়া জোরে বলো / mute দেখো", rms))
			default:
				report(fmt.Sprintf("১) মাইক: ✓ শোনা যাচ্ছে (level %.3f)", rms))
			}
		}
		if ctx.Err() != nil {
			report("বাতিল করা হইছে।")
			setStatus("বাতিল হইছে", "Ready — F9 বাংলা / F10 English।")
			return
		}

		// 2) Models: available + full checksum
		for _, lang := range []string{"bn", "en"} {
			m := models[lang]
			path, ok := modelPresent(dir, m)
			if !ok {
				report(fmt.Sprintf("২) %s model: ✗ Available নাই — Download button চাপো", m.name))
				continue
			}
			if err := verifyModelSHA(ctx, path, m); err != nil {
				report(fmt.Sprintf("২) %s model: ✗ %v", m.name, err))
			} else {
				report(fmt.Sprintf("২) %s model: ✓ Available আছে, checksum ঠিক", m.name))
			}
		}
		if ctx.Err() != nil {
			report("বাতিল করা হইছে।")
			setStatus("বাতিল হইছে", "Ready — F9 বাংলা / F10 English।")
			return
		}

		// 3) Engine probe
		engine, err := enginePath(dir)
		if err != nil {
			report("৩) Engine: ✗ " + err.Error())
			setStatus("Test শেষ — সমস্যা আছে", "উপরে কোনটা ✗ দেখো। Log পাঠাইলে ঠিক করে দিবো।")
			return
		}
		if err := engineProbe(ctx, engine); err != nil {
			report("৩) Engine: ✗ " + err.Error())
			setStatus("Test শেষ — engine সমস্যা", "Log file-টা পাঠাও, ঠিক করে দিবো।")
			return
		}
		report("৩) Engine: ✓ চলতেছে")

		// 4) Sample transcription (bundled Bengali sample)
		if path, ok := modelPresent(dir, models["bn"]); ok {
			wav := filepath.Join(dir, "selftest-sample.wav")
			os.WriteFile(wav, sampleBnWavBytes(), 0o644)
			setStatus("Test: নমুনা বাংলা লেখা বানাচ্ছি…", "Timer চলতেছে, window আটকাবে না।")
			start := time.Now()
			text, err := transcribeCtx(ctx, engine, path, models["bn"], wav, 5*time.Minute,
				func(elapsed time.Duration) {
					setStatus(fmt.Sprintf("Test: লেখা বানাচ্ছি… %d সেকেন্ড", int(elapsed.Seconds())), "অপেক্ষা করো অথবা Cancel চাপো।")
				})
			if err != nil {
				report("৪) নমুনা লেখা: ✗ " + err.Error())
			} else if text == "" {
				report("৪) নমুনা লেখা: ✗ কিছু বুঝে নাই")
			} else {
				report(fmt.Sprintf("৪) নমুনা লেখা: ✓ (%.0f সেকেন্ড) %s", time.Since(start).Seconds(), text))
			}
		} else {
			report("৪) নমুনা লেখা: — বাংলা model নাই, আগে download করো")
		}
		setProgress(-1)
		setStatus("Test শেষ", "সব ✓ হইলে F9 চেপে ধরে বললেই লেখা হবে। ✗ থাকলে ওইটা ঠিক করো / log পাঠাও।")
		beep(990, 100)
	})
}

// ---------- tray ----------

var trayAdded bool
var lastTrayTip string

func trayIcon(tip, info string) {
	if hwndMain == 0 {
		return
	}
	if info == "" && trayAdded && tip == lastTrayTip {
		return // no Explorer spam on every status tick
	}
	lastTrayTip = tip
	var nid notifyIconData
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwndMain
	nid.uID = 1
	nid.uFlags = 0x1 | 0x2 | 0x4
	nid.uCallbackMessage = wmTray
	nid.hIcon = hIconApp
	copyUTF16(nid.szTip[:], tip)
	if info != "" {
		nid.uFlags |= 0x10
		copyUTF16(nid.szInfo[:], info)
		copyUTF16(nid.szInfoTitle[:], "Hex Dictate — বাংলা + English")
		nid.dwInfoFlags = 1
	}
	if trayAdded {
		pShellNotifyIconW.Call(1, uintptr(unsafe.Pointer(&nid))) // NIM_MODIFY
	} else {
		pShellNotifyIconW.Call(0, uintptr(unsafe.Pointer(&nid))) // NIM_ADD
		trayAdded = true
	}
}

func trayTip(tip string) {
	if len([]rune(tip)) > 120 {
		tip = string([]rune(tip)[:120])
	}
	trayIcon(tip, "")
}

func trayBalloon(info string) { trayIcon("Hex Dictate — F9 বাংলা / F10 English", info) }

func trayRemove() {
	trayAdded = false
	var nid notifyIconData
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwndMain
	nid.uID = 1
	pShellNotifyIconW.Call(2, uintptr(unsafe.Pointer(&nid)))
}

func showTrayMenu() {
	menu, _, _ := pCreatePopupMenu.Call()
	add := func(id uintptr, label string) {
		pAppendMenuW.Call(menu, 0, id, uintptr(unsafe.Pointer(u16(label))))
	}
	sep := func() { pAppendMenuW.Call(menu, 0x800, 0, 0) }
	add(menuOpen, "Open / খোলো")
	add(menuBn, "বাংলা বলো ("+keyName(settingHotBn)+")")
	add(menuEn, "Speak English ("+keyName(settingHotEn)+")")
	sep()
	add(menuPause, pauseLabel())
	add(menuSettings, "Settings / অপশন (window খোলো)")
	add(menuTest, "Test করো (mic/model/engine)")
	add(menuMinimize, "Minimize / taskbar-এ নামাও")
	sep()
	add(menuUpdate, "Update আছে কিনা দেখো")
	add(menuAbout, "About / version "+appVersion)
	add(menuRestart, "Restart / আবার চালু করো")
	add(menuUninstall, "Uninstall / পুরোপুরি মুছে ফেলো")
	sep()
	add(menuExit, "Exit / পুরোপুরি বন্ধ করো (quit)")
	var pt struct{ x, y int32 }
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	pSetForegroundWindow.Call(hwndMain)
	pTrackPopupMenu.Call(menu, 0x0002, uintptr(pt.x), uintptr(pt.y), 0, hwndMain, 0)
	pDestroyMenu.Call(menu)
}

// ---------- app icon (drawn at runtime: green rounded square + mic) --

func makeAppIcon() uintptr {
	// embedded .ico resource (id 1): window/taskbar/tray/desktop
	if hInst, _, _ := pGetModuleHandleW.Call(0); hInst != 0 {
		if icon, _, _ := pLoadIconW.Call(hInst, 1); icon != 0 {
			logLine("ICON loaded from embedded resource")
			return icon
		}
	}
	logLine("ICON resource missing, drawing fallback")
	const S = 32
	bgra := make([]byte, S*S*4)
	set := func(x, y int, r, g, b, a byte) {
		if x < 0 || y < 0 || x >= S || y >= S {
			return
		}
		o := (y*S + x) * 4
		bgra[o], bgra[o+1], bgra[o+2], bgra[o+3] = b, g, r, a
	}
	for y := 0; y < S; y++ {
		for x := 0; x < S; x++ {
			// rounded corners
			cx, cy := x, y
			if cx > S-1-cx {
				cx = S - 1 - cx
			}
			if cy > S-1-cy {
				cy = S - 1 - cy
			}
			if cx < 6 && cy < 6 && (6-cx)*(6-cx)+(6-cy)*(6-cy) > 36 {
				continue
			}
			set(x, y, 0x0E, 0x7A, 0x4F, 0xFF) // green
		}
	}
	// white microphone: capsule + stem + base
	for y := 5; y <= 17; y++ {
		for x := 13; x <= 18; x++ {
			if (y == 5 || y == 17) && (x == 13 || x == 18) {
				continue
			}
			set(x, y, 0xFF, 0xFF, 0xFF, 0xFF)
		}
	}
	for y := 18; y <= 23; y++ {
		for x := 15; x <= 16; x++ {
			set(x, y, 0xFF, 0xFF, 0xFF, 0xFF)
		}
	}
	for x := 10; x <= 21; x++ {
		set(x, 24, 0xFF, 0xFF, 0xFF, 0xFF)
		set(x, 25, 0xFF, 0xFF, 0xFF, 0xFF)
	}
	// arc around capsule
	for _, p := range [][2]int{{10, 13}, {10, 14}, {10, 15}, {10, 16}, {21, 13}, {21, 14}, {21, 15}, {21, 16}, {11, 18}, {20, 18}, {12, 19}, {19, 19}} {
		set(p[0], p[1], 0xFF, 0xFF, 0xFF, 0xFF)
	}
	hbmColor, _, _ := pCreateBitmap.Call(S, S, 1, 32, uintptr(unsafe.Pointer(&bgra[0])))
	mask := make([]byte, S*S/8)
	hbmMask, _, _ := pCreateBitmap.Call(S, S, 1, 1, uintptr(unsafe.Pointer(&mask[0])))
	type iconInfo struct {
		fIcon    int32
		xHotspot uint32
		yHotspot uint32
		hbmMask  uintptr
		hbmColor uintptr
	}
	ii := iconInfo{fIcon: 1, hbmMask: hbmMask, hbmColor: hbmColor}
	icon, _, _ := pCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	if icon == 0 {
		icon, _, _ = pLoadIconW.Call(0, 32512)
	}
	return icon
}

// ---------- window ----------

func makeFont(size int32, bold bool) uintptr {
	weight := uintptr(400)
	if bold {
		weight = 700
	}
	f, _, _ := pCreateFontW.Call(
		uintptr(uint32(-size)), 0, 0, 0, weight, 0, 0, 0,
		1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u16("Nirmala UI"))))
	return f
}

// Every child is remembered with its design position so the whole
// content can scroll when the window is capped to a small screen
// (1366x768 at 125%/150% DPI). Design content height:
const contentH = 784

type childPos struct {
	hwnd       uintptr
	x, y, w, h int
}

var children []childPos
var scrollOff int
var viewH = contentH

func child(class, text string, style uintptr, x, y, w, h int, id uintptr, font uintptr) uintptr {
	hwnd, _, _ := pCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(u16(class))),
		uintptr(unsafe.Pointer(u16(text))),
		wsChild|wsVisible|style,
		uintptr(x), uintptr(y-scrollOff), uintptr(w), uintptr(h),
		hwndMain, id, 0, 0)
	if font != 0 {
		pSendMessageW.Call(hwnd, 0x0030, font, 1) // WM_SETFONT
	}
	children = append(children, childPos{hwnd, x, y, w, h})
	return hwnd
}

// applyScroll moves all children to the current scroll offset and
// syncs the scrollbar. UI thread only; pure window moves, no IO.
func applyScroll() {
	scrollOff = clampScroll(scrollOff, contentH, viewH)
	for _, c := range children {
		pMoveWindow.Call(c.hwnd, uintptr(c.x), uintptr(c.y-scrollOff),
			uintptr(c.w), uintptr(c.h), 1)
	}
	type scrollInfo struct {
		cbSize, fMask     uint32
		nMin, nMax, nPage int32
		nPos, nTrackPos   int32
	}
	si := scrollInfo{cbSize: 28, fMask: 0x1 | 0x2 | 0x4, // RANGE|PAGE|POS
		nMin: 0, nMax: int32(contentH - 1), nPage: int32(viewH), nPos: int32(scrollOff)}
	pSetScrollInfo.Call(hwndMain, 1, uintptr(unsafe.Pointer(&si)), 1) // SB_VERT
	redrawAll()
}

var bgBrush uintptr

// Startup progress: background init publishes the current step;
// the UI timer animates a spinner + elapsed seconds (heartbeat proof
// and >10s watchdog). nil step = startup finished.
var startupStep atomic.Value // string
var startupSince time.Time

func setStartupStep(step string) {
	if step == "" {
		startupStep.Store("")
		return
	}
	startupStep.Store(step)
	logLine("STARTUP step: %s", step)
}

func wndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) (ret uintptr) {
	// A panic in any button/menu handler must not kill/freeze the
	// app: log it, show Bengali error, keep pumping.
	defer func() {
		if r := recover(); r != nil {
			logLine("PANIC in wndProc msg=0x%x: %v", message, r)
			setStatus("একটা সমস্যা হইছিল, সামলাইয়া নিছি",
				fmt.Sprintf("Error: %v — app চলতেছে, আবার চেষ্টা করো।", r))
			ret = 0
		}
	}()
	switch message {
	case wmStatusUpdate:
		refreshUI()
		return 0
	case wmLevelUpdate:
		refreshLevel()
		return 0
	case wmKeyEvent:
		lang := "bn"
		if wParam == 2 {
			lang = "en"
		}
		keyEvent(lang, lParam == 1)
		return 0
	case wmShowWindow:
		showMainWindow()
		return 0
	case wmQuitApp:
		quitApp()
		return 0
	case wmHotkey: // fallback if hook unavailable
		switch wParam {
		case hotBn, hotBnAlt:
			buttonToggle("bn")
		case hotEn, hotEnAlt:
			buttonToggle("en")
		}
		return 0
	case wmTray:
		switch lParam {
		case wmRButtonUp:
			showTrayMenu()
		case wmLButtonUp, wmLButtonDblClk:
			showMainWindow()
		}
		return 0
	case wmCommand:
		switch wParam & 0xFFFF {
		case idBtnBn, menuBn:
			buttonToggle("bn")
		case idBtnEn, menuEn:
			buttonToggle("en")
		case menuOpen:
			showMainWindow()
		case idBtnHide:
			hideToTray(true)
		case idBtnLog:
			pShellExecuteW.Call(0, uintptr(unsafe.Pointer(u16("open"))),
				uintptr(unsafe.Pointer(u16(filepath.Join(appDir(), "hex-dictate.log")))), 0, 0, swShow)
		case idChkTopmost:
			r, _, _ := pSendMessageW.Call(hChkTopmost, bmGetCheck, 0, 0)
			settingTopmost = r == 1
			applyTopmost()
			saveSettings()
		case idBtnTest:
			selfTest()
		case idBtnCancel:
			cancelCurrent()
		case idBtnDlBn:
			downloadModelBtn("bn")
		case idBtnDlEn:
			downloadModelBtn("en")
		case idBtnDesktop:
			safeGo("worker", func() {
				if _, err := createDesktopShortcut(); err == nil {
					setStatus("Desktop icon বানানো হইছে!",
						"Desktop-এ \"Hex Dictate (বাংলা-English)\" icon-এ click করলেই চলবে।")
					trayBalloon("Desktop icon বানানো হইছে — Desktop থেকে click করলেই Hex Dictate চলবে।")
				} else {
					setStatus("Desktop icon বানানো গেল না", err.Error())
				}
			})
		case idChkAutostart:
			r, _, _ := pSendMessageW.Call(hChkAutostart, bmGetCheck, 0, 0)
			settingAutostart = r == 1
			setAutostart(settingAutostart)
			saveSettings()
			if settingAutostart {
				setStatus("Automatic run ON", "Windows চালু হইলেই Hex Dictate tray-তে নিজে নিজে চালু হবে।")
			} else {
				setStatus("Automatic run OFF", "Windows চালু হইলে নিজে চালু হবে না — Desktop icon-এ click করে চালাও।")
			}
		case idChkBeep:
			r, _, _ := pSendMessageW.Call(hChkBeep, bmGetCheck, 0, 0)
			settingBeep = r == 1
			saveSettings()
		case idBtnMinimize, menuMinimize:
			showMainWindow()
			minimizeToTaskbar()
		case idBtnHotBn:
			cycleHotkey("bn")
		case idBtnHotEn:
			cycleHotkey("en")
		case idBtnMic:
			cycleMic()
		case idBtnPause, menuPause:
			togglePause()
		case menuSettings:
			showMainWindow()
		case menuTest:
			showMainWindow()
			selfTest()
		case idBtnRestart, menuRestart:
			restartApp()
		case idBtnUpdate, menuUpdate:
			checkUpdate()
		case idBtnAbout, menuAbout:
			aboutBox()
		case idBtnLogFolder:
			openFolder(appDir())
		case idBtnModelDir:
			openFolder(filepath.Join(appDir(), "models"))
		case idBtnDelModels:
			deleteModelsAction()
		case idBtnUninstall, menuUninstall:
			uninstallAction()
		case idBtnExit, menuExit:
			quitApp()
		}
		return 0
	case wmTimer:
		// Heartbeat: proves the UI pump is alive during heavy work,
		// updates recording elapsed, and re-installs the keyboard
		// hook periodically (Windows silently removes LL hooks whose
		// callback is delayed — then F9/F10 would do nothing).
		seq := heartbeatSeq.Add(1)
		mu.Lock()
		isRec, isBusy, since := recording, busy || starting, recSince
		mu.Unlock()
		if (isRec || isBusy) && seq%20 == 0 {
			logLine("HEARTBEAT ui-alive seq=%d recording=%v busy=%v busyElapsed=%s",
				seq, isRec, isBusy, busyElapsed().Round(time.Second))
		}
		// Startup spinner + watchdog: animated proof the UI is alive
		// while background init runs; a step over 10s is named.
		if st := startupStep.Load(); st != nil && st.(string) != "" {
			step := st.(string)
			elapsed := time.Since(startupSince)
			spin := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}[seq%10]
			msg := fmt.Sprintf("%s %s — %d সেকেন্ড", spin, step, int(elapsed.Seconds()))
			if elapsed > 10*time.Second {
				msg += "। বেশি সময় লাগতেছে — চাইলে Cancel চাপো, না হইলে অপেক্ষা করো, window আটকায় নাই।"
				if seq%40 == 0 {
					logLine("STARTUP watchdog step=%q elapsed=%s ui-alive seq=%d", step, elapsed.Round(time.Second), seq)
				}
			}
			pSetWindowTextW.Call(hDetail, uintptr(unsafe.Pointer(u16(msg))))
		}
		if isRec && !since.IsZero() {
			secs := int(time.Since(since).Seconds())
			pSetWindowTextW.Call(hDetail, uintptr(unsafe.Pointer(u16(
				fmt.Sprintf("Recording %d সেকেন্ড / সর্বোচ্চ 120 — শেষ হলে key ছাড়ো বা আবার চাপো। Bar নড়লে শোনা যাচ্ছে।", secs)))))
		}
		if seq%240 == 0 && !demoMode && hookHandle != 0 {
			pUnhookWindowsHookEx.Call(hookHandle)
			hInst, _, _ := pGetModuleHandleW.Call(0)
			h, _, _ := pSetWindowsHookExW.Call(13, hookCallback(), hInst, 0)
			if h != 0 {
				hookHandle = h
				logLine("HOOK re-installed (watchdog)")
			}
		}
		return 0
	case wmVScroll:
		switch wParam & 0xFFFF {
		case 0: // SB_LINEUP
			scrollOff -= 40
		case 1: // SB_LINEDOWN
			scrollOff += 40
		case 2: // SB_PAGEUP
			scrollOff -= viewH
		case 3: // SB_PAGEDOWN
			scrollOff += viewH
		case 5: // SB_THUMBTRACK
			scrollOff = int(int32(wParam >> 16))
		}
		applyScroll()
		return 0
	case wmMouseWheel:
		delta := int(int16(wParam >> 16))
		scrollOff -= delta / 2
		applyScroll()
		return 0
	case wmSize:
		viewH = int(lParam>>16) & 0xFFFF
		if viewH <= 0 {
			viewH = contentH
		}
		applyScroll()
		return 0
	case wmClose:
		hideToTray(true) // close = minimize to tray, keeps running
		return 0
	case wmCtlColorStatic:
		pSetBkMode.Call(wParam, 1) // TRANSPARENT
		pSetTextColor.Call(wParam, 0x00222222)
		return bgBrush
	case wmDestroy:
		if quitting {
			trayRemove()
			pPostQuitMessage.Call(0)
		}
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return r
}

func applyTopmost() {
	insertAfter := uintptr(0xFFFFFFFFFFFFFFFE) // HWND_NOTOPMOST (-2)
	if settingTopmost {
		insertAfter = 0xFFFFFFFFFFFFFFFF // HWND_TOPMOST (-1)
	}
	pSetWindowPos.Call(hwndMain, insertAfter, 0, 0, 0, 0, 0x0001|0x0002|0x0010) // NOSIZE|NOMOVE|NOACTIVATE
}

func createMainWindow() {
	hInst, _, _ := pGetModuleHandleW.Call(0)
	hIconApp = makeAppIcon()
	bgBrush, _, _ = pCreateSolidBrush.Call(0x00F7F7F2)
	cursor, _, _ := pLoadCursorW.Call(0, 32512)
	className := u16("HexDictateWindow")
	wc := wndClassEx{
		cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     hInst,
		hIcon:         hIconApp,
		hCursor:       cursor,
		hbrBackground: bgBrush,
		lpszClassName: className,
		hIconSm:       hIconApp,
	}
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	// common controls for progress bars
	type icc struct {
		size  uint32
		flags uint32
	}
	iccVal := icc{size: 8, flags: 0x20} // ICC_PROGRESS_CLASS
	pInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&iccVal)))

	// Fit the work area (taskbar excluded) at any DPI; content
	// scrolls if capped. HEX_WIN_H forces a height (tests).
	type rect struct{ l, t, r, b int32 }
	var wa rect
	workW, workH := 0, 0
	if r, _, _ := pSystemParametersInfoW.Call(0x0030, 0, uintptr(unsafe.Pointer(&wa)), 0); r != 0 {
		workW, workH = int(wa.r-wa.l), int(wa.b-wa.t)
	}
	if workW == 0 {
		sw, _, _ := pGetSystemMetrics.Call(0)
		sh, _, _ := pGetSystemMetrics.Call(1)
		workW, workH = int(sw), int(sh)
	}
	W, H := fitWindowSize(584, 824, workW, workH) // +24 for scrollbar+borders
	if v := os.Getenv("HEX_WIN_H"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 300 {
			H = n
		}
	}
	viewH = H - 40 // caption approx; WM_SIZE corrects it
	x := int(wa.l) + workW - W - 24
	y := int(wa.t) + workH - H - 12
	if x < 0 {
		x = 40
	}
	if y < 0 {
		y = 0
	}
	logLine("WINDOW work=%dx%d size=%dx%d pos=%d,%d", workW, workH, W, H, x, y)
	exStyle := uintptr(0) // normal window: taskbar button + minimize
	if settingTopmost {
		exStyle |= wsExTopmost
	}
	hwnd, _, _ := pCreateWindowExW.Call(exStyle,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(u16("Hex Dictate v"+appVersion+" — বাংলা + English"))),
		wsPopup|wsCaption|wsSysMenu|wsMinimizeBox|wsVScroll,
		uintptr(x), uintptr(y), uintptr(W), uintptr(H), 0, 0, hInst, 0)
	hwndMain = hwnd

	fTitle := makeFont(22, true)
	fStatus := makeFont(19, true)
	fNormal := makeFont(15, false)
	fSmall := makeFont(13, false)

	child("STATIC", "Hex Dictate v"+appVersion+" — মুখে বলো, লেখা হবে", ssLeft, 18, 10, 524, 30, 0, fTitle)
	hStatus = child("STATIC", uiTitle, ssLeft, 18, 42, 524, 28, 0, fStatus)
	hDetail = child("STATIC", uiDetail, ssLeft, 18, 70, 524, 36, 0, fNormal)
	hProgress = child("msctls_progress32", "", 0, 18, 108, 524, 18, 0, 0)
	pSendMessageW.Call(hProgress, pbmSetRange, 0, uintptr(100<<16))
	pShowWindow.Call(hProgress, swHide)
	child("STATIC", "মাইক level (বললে bar নড়বে):", ssLeft, 18, 130, 524, 20, 0, fSmall)
	hLevel = child("msctls_progress32", "", 0, 18, 150, 524, 16, 0, 0)
	pSendMessageW.Call(hLevel, pbmSetRange, 0, uintptr(100<<16))

	hBtnBn = child("BUTTON", "বাংলা বলো  (F9)", bsPushButton|wsTabStop, 18, 174, 262, 42, idBtnBn, fStatus)
	hBtnEn = child("BUTTON", "Speak English  (F10)", bsPushButton|wsTabStop, 288, 174, 254, 42, idBtnEn, fStatus)

	hTranscript = child("STATIC", "শেষ লেখা: "+uiTranscript, ssLeft|wsBorder, 18, 224, 524, 50, 0, fSmall)

	child("STATIC", "Model অবস্থা:", ssLeft, 18, 282, 200, 20, 0, fSmall)
	hModelBn = child("STATIC", "বাংলা model: …", ssLeft, 18, 302, 366, 24, 0, fNormal)
	hBtnDlBn = child("BUTTON", "Download করো", bsPushButton, 392, 300, 150, 28, idBtnDlBn, fSmall)
	hModelEn = child("STATIC", "English model: …", ssLeft, 18, 334, 366, 24, 0, fNormal)
	hBtnDlEn = child("BUTTON", "Download করো", bsPushButton, 392, 332, 150, 28, idBtnDlEn, fSmall)

	child("STATIC", "কীভাবে: cursor রাখো যেখানে লিখতে চাও (browser / Notepad)।\nF9 ধরে বাংলা বলো, ছাড়লেই লেখা। English = F10।\nঅথবা একবার চাপো, বলো, আবার চাপো। Backup: Ctrl+Alt+B/E।\nX করলে tray-তে চলবে। পুরোপুরি বন্ধ: Exit।",
		ssLeft, 18, 366, 524, 64, 0, fSmall)

	hChkTopmost = child("BUTTON", "Window সবসময় উপরে", bsAutoCheckBox, 18, 436, 200, 22, idChkTopmost, fSmall)
	hChkBeep = child("BUTTON", "Beep শব্দ", bsAutoCheckBox, 228, 436, 110, 22, idChkBeep, fSmall)
	child("BUTTON", "Log খোলো", bsPushButton, 348, 432, 82, 28, idBtnLog, fSmall)
	child("BUTTON", "Tray-তে লুকাও", bsPushButton, 438, 432, 104, 28, idBtnHide, fSmall)
	hChkAutostart = child("BUTTON", "Windows চালু হইলে automatic run", bsAutoCheckBox, 18, 466, 320, 24, idChkAutostart, fSmall)
	child("BUTTON", "Desktop icon বানাও", bsPushButton, 348, 464, 194, 30, idBtnDesktop, fSmall)
	child("BUTTON", "Test করো (mic/model/engine)", bsPushButton|wsTabStop, 18, 500, 300, 38, idBtnTest, fStatus)
	hBtnCancel = child("BUTTON", "Cancel / বাতিল", bsPushButton|wsTabStop, 330, 500, 212, 38, idBtnCancel, fStatus)
	pEnableWindow.Call(hBtnCancel, 0)

	// --- Boss's extra options (2026-12-29) ---
	child("STATIC", "অপশন / Options:", ssLeft, 18, 546, 300, 20, 0, fStatus)
	hBtnMinimize = child("BUTTON", "Minimize (taskbar)", bsPushButton, 18, 570, 168, 30, idBtnMinimize, fSmall)
	child("BUTTON", "Tray-তে minimize", bsPushButton, 194, 570, 168, 30, idBtnHide, fSmall)
	hBtnExit = child("BUTTON", "Exit / পুরোপুরি বন্ধ", bsPushButton, 370, 570, 172, 30, idBtnExit, fSmall)
	hBtnHotBn = child("BUTTON", "বাংলা key: F9 (বদলাও)", bsPushButton, 18, 604, 262, 30, idBtnHotBn, fSmall)
	hBtnHotEn = child("BUTTON", "English key: F10 (change)", bsPushButton, 288, 604, 254, 30, idBtnHotEn, fSmall)
	hBtnMic = child("BUTTON", "🎤 Mic: Default (বদলাও)", bsPushButton, 18, 638, 340, 30, idBtnMic, fSmall)
	hBtnPause = child("BUTTON", pauseLabel(), bsPushButton, 366, 638, 176, 30, idBtnPause, fSmall)
	hBtnLogFolder = child("BUTTON", "Log folder খোলো", bsPushButton, 18, 672, 168, 30, idBtnLogFolder, fSmall)
	hBtnModelDir = child("BUTTON", "Model folder খোলো", bsPushButton, 194, 672, 168, 30, idBtnModelDir, fSmall)
	hBtnDelModels = child("BUTTON", "Model মুছো", bsPushButton, 370, 672, 172, 30, idBtnDelModels, fSmall)
	hBtnUpdate = child("BUTTON", "Update দেখো", bsPushButton, 18, 706, 168, 30, idBtnUpdate, fSmall)
	hBtnAbout = child("BUTTON", "About / v"+appVersion, bsPushButton, 194, 706, 168, 30, idBtnAbout, fSmall)
	hBtnRestart = child("BUTTON", "Restart / আবার চালু", bsPushButton, 370, 706, 172, 30, idBtnRestart, fSmall)
	hBtnUninstall = child("BUTTON", "🗑 Uninstall / পুরোপুরি মুছে ফেলো", bsPushButton, 18, 740, 524, 32, idBtnUninstall, fNormal)
	if settingTopmost {
		pSendMessageW.Call(hChkTopmost, bmSetCheck, 1, 0)
	}
	if settingBeep {
		pSendMessageW.Call(hChkBeep, bmSetCheck, 1, 0)
	}
	if settingAutostart {
		pSendMessageW.Call(hChkAutostart, bmSetCheck, 1, 0)
	}
	refreshOptionLabels()
}

// ---------- single instance with frozen/old-copy takeover ----------

// instanceFile records pid+version of the running copy so a new copy
// can tell a healthy same-version instance (focus it) from Boss's
// frozen old copy (terminate + replace it). Without this, launching
// the fixed EXE only focused the frozen window and exited.
func instanceFile() string { return filepath.Join(appDir(), "instance.txt") }

func writeInstanceFile() {
	os.WriteFile(instanceFile(),
		[]byte(fmt.Sprintf("%d\n%s\n%s\n", os.Getpid(), appVersion, exePath())), 0o644)
}

func readInstanceFile() (pid int, version string) {
	data, err := os.ReadFile(instanceFile())
	if err != nil {
		return 0, ""
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) >= 1 {
		pid, _ = strconv.Atoi(strings.TrimSpace(lines[0]))
	}
	if len(lines) >= 2 {
		version = strings.TrimSpace(lines[1])
	}
	return pid, version
}

// processIsHexDictate guards against PID reuse before terminating.
func processIsHexDictate(pid int) bool {
	h, _, _ := pOpenProcess.Call(0x1000, 0, uintptr(pid)) // QUERY_LIMITED_INFORMATION
	if h == 0 {
		return false
	}
	defer pCloseHandle.Call(h)
	buf := make([]uint16, 520)
	size := uint32(len(buf))
	r, _, _ := pQueryFullProcessImageNameW.Call(h, 0,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r == 0 {
		return false
	}
	return strings.Contains(strings.ToLower(syscall.UTF16ToString(buf)), "hex-dictate")
}

func terminatePid(pid int) bool {
	h, _, _ := pOpenProcess.Call(0x0001|0x00100000, 0, uintptr(pid)) // TERMINATE|SYNCHRONIZE
	if h == 0 {
		return false
	}
	defer pCloseHandle.Call(h)
	r, _, _ := pTerminateProcess.Call(h, 1)
	if r == 0 {
		return false
	}
	pWaitForSingleObject.Call(h, 5000)
	return true
}

// windowResponsive: SendMessageTimeout(WM_NULL) — a frozen window
// (no pumping thread) times out instead of hanging us.
func windowResponsive(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	var res uintptr
	r, _, _ := pSendMessageTimeoutW.Call(hwnd, 0, 0, 0, 0x0002, // SMTO_ABORTIFHUNG
		1500, uintptr(unsafe.Pointer(&res)))
	return r != 0
}

// acquireSingleInstance returns false when this copy should exit
// (healthy copy focused). Frozen/older copies are replaced.
func acquireSingleInstance(restartWait bool) bool {
	for attempt := 0; attempt < 60; attempt++ {
		// Use the errno returned by Call itself: a separate
		// GetLastError call is clobbered by the Go runtime between
		// syscalls, so ERROR_ALREADY_EXISTS was never seen and every
		// launch thought it owned the mutex.
		h, _, errno := pCreateMutexW.Call(0, 1, uintptr(unsafe.Pointer(u16("HexDictateSingleInstance"))))
		e := uintptr(0)
		if en, ok := errno.(syscall.Errno); ok {
			e = uintptr(en)
		}
		if e != 183 { // we own it
			logLine("SINGLE-INSTANCE acquired attempt=%d", attempt)
			return true
		}
		if h != 0 {
			pCloseHandle.Call(h)
		}
		if restartWait {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		pid, ver := readInstanceFile()
		hwnd, _, _ := pFindWindowW.Call(uintptr(unsafe.Pointer(u16("HexDictateWindow"))), 0)
		resp := windowResponsive(hwnd)
		decision := takeoverDecision(ver, appVersion, resp)
		logLine("SINGLE-INSTANCE existing pid=%d version=%q responsive=%v decision=%s",
			pid, ver, resp, decision)
		if decision == "focus" {
			if hwnd != 0 {
				pPostMessageW.Call(hwnd, wmShowWindow, 0, 0)
			}
			return false
		}
		// replace: kill the frozen/old copy, then take the mutex
		if pid > 0 && pid != os.Getpid() && processIsHexDictate(pid) {
			if terminatePid(pid) {
				logLine("SINGLE-INSTANCE terminated old pid=%d", pid)
			} else {
				logLine("SINGLE-INSTANCE terminate pid=%d failed", pid)
			}
		} else {
			logLine("SINGLE-INSTANCE old pid unknown/not ours (%d); waiting for mutex", pid)
			time.Sleep(500 * time.Millisecond)
		}
	}
	logLine("SINGLE-INSTANCE could not acquire after retries; starting anyway")
	return true
}

// safeGo runs a background job with panic recovery: a crash in any
// worker becomes a Bengali error in the window + log, never a dead
// or frozen app.
func safeGo(name string, fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				logLine("PANIC in %s: %v", name, r)
				setStartupStep("")
				setStatus("একটা সমস্যা হইছিল, সামলাইয়া নিছি",
					fmt.Sprintf("%s-এ error: %v — app চলতেছে, আবার চেষ্টা করো। Log-এ details আছে।", name, r))
				postUI(wmShowWindow)
			}
		}()
		fn()
	}()
}

func runDictation() {
	// THE startup-freeze root cause: Win32 windows, the message pump
	// and the low-level keyboard hook are bound to the OS thread that
	// created them. Go migrates goroutines between OS threads unless
	// locked — then GetMessage waits on the wrong thread's queue, the
	// window paints half-way and Windows marks it "Not Responding".
	// Lock this goroutine to its OS thread for the app's lifetime.
	runtime.LockOSThread()
	defer func() {
		if r := recover(); r != nil {
			logLine("PANIC in UI thread: %v", r)
			messageBox(fmt.Sprintf("Hex Dictate-এ একটা সমস্যা হইছে:\n%v\n\nLog file-এ details আছে (hex-dictate.log)। App আবার চালাও।", r),
				"Hex Dictate v"+appVersion+" — সমস্যা হইছে", mbOK|mbIconError)
		}
	}()
	startupSince = time.Now()
	logLine("START v%s pid=%d args=%v", appVersion, os.Getpid(), os.Args[1:])

	// DPI awareness before any window: crisp + correct size at
	// 125%/150% scaling.
	if r, _, _ := pSetProcessDpiAwarenessContext.Call(0xFFFFFFFFFFFFFFFC); r == 0 { // PER_MONITOR_AWARE_V2 (-4)
		pSetProcessDPIAware.Call()
	}

	loadSettings()
	installStatusHooks()

	for _, a := range os.Args {
		if a == "--uninstall" || a == "--uninstall-keep-models" || a == "--uninstall-delete-models" {
			if a == "--uninstall" {
				proceed, keepModels := confirmUninstall()
				if !proceed {
					return
				}
				performUninstall(keepModels, true)
			} else {
				performUninstall(a == "--uninstall-keep-models", false)
			}
			return
		}
	}

	demo := ""
	for i, a := range os.Args {
		if a == "--demo" && i+1 < len(os.Args) {
			demo = os.Args[i+1]
		}
	}
	actionsTest := false
	for _, a := range os.Args {
		if a == "--actions-test" {
			actionsTest = true
		}
	}
	demoMode = demo != "" || actionsTest
	startInTray := false
	restartWait := false
	for _, a := range os.Args {
		if a == "--tray" || a == "--minimized" {
			startInTray = true
		}
		if a == "--restart-wait" {
			restartWait = true
		}
	}

	if !demoMode {
		setStartupStep("আগের copy আছে কিনা দেখতেছি")
		if !acquireSingleInstance(restartWait) {
			logLine("SINGLE-INSTANCE: healthy copy focused, exiting")
			return
		}
		writeInstanceFile()
	}

	// Window FIRST, pump immediately after: every heavy init step
	// (registry, shortcut, engine extract/probe, model check) runs
	// in background goroutines with named progress + watchdog.
	setStartupStep("Window খুলতেছি")
	createMainWindow()
	if startInTray && !demoMode {
		logLine("START in tray (--tray)")
	} else {
		pShowWindow.Call(hwndMain, swShow)
	}
	applyScroll()
	logLine("WINDOW shown after %s", time.Since(startupSince).Round(time.Millisecond))
	trayIcon("Hex Dictate v"+appVersion+" — F9 বাংলা / F10 English", "")
	if startInTray && !demoMode {
		trayBalloon("Hex Dictate v" + appVersion + " tray-তে চালু হইছে। F9 বাংলা / F10 English — cursor যেখানে, লেখা সেখানে।")
	}
	refreshUI()
	pSetTimer.Call(hwndMain, 1, 250, 0) // spinner/heartbeat/watchdog

	if actionsTest {
		setStartupStep("")
		setStatus("Ready — F9 বাংলা / F10 English", "Actions test চলতেছে…")
		safeGo("actions-test", func() {
			step := func(name string, fn func()) {
				defer func() {
					if r := recover(); r != nil {
						logLine("ACTION-TEST %s PANIC %v", name, r)
					}
				}()
				fn()
				logLine("ACTION-TEST %s ok", name)
			}
			time.Sleep(600 * time.Millisecond)
			step("hotkey-cycle", func() { cycleHotkey("bn"); cycleHotkey("en"); cycleHotkey("bn"); cycleHotkey("en") })
			step("pause-toggle", func() { togglePause(); togglePause() })
			step("mic-cache", func() { refreshMicCacheAsync(); time.Sleep(800 * time.Millisecond); _ = micLabel(); cycleMic() })
			step("minimize-restore", func() { minimizeToTaskbar(); time.Sleep(400 * time.Millisecond); showMainWindow() })
			step("tray-hide-show", func() { hideToTray(false); time.Sleep(400 * time.Millisecond); showMainWindow() })
			step("cancel", func() { registerCancel("actions-test"); cancelBusy(); clearCancel(); cancelCurrent() })
			step("update-check", func() { checkUpdate(); time.Sleep(2500 * time.Millisecond) })
			step("delete-models-temp", func() {
				d, _ := os.MkdirTemp("", "hex-del-test")
				os.MkdirAll(filepath.Join(d, "models"), 0o755)
				os.WriteFile(filepath.Join(d, "models", "x.gguf"), make([]byte, 1000), 0o644)
				freed, err := deleteModelFiles(d)
				logLine("ACTION-TEST delete-models freed=%d err=%v", freed, err)
			})
			step("self-test", func() { selfTest(); time.Sleep(6 * time.Second) })
			logLine("ACTION-TEST ALL DONE")
			time.Sleep(500 * time.Millisecond)
			postUI(wmQuitApp)
		})
	} else if demoMode {
		setStartupStep("")
		switch demo {
		case "recording":
			setStatus("Recording… বাংলা (Bengali) বলো", "শেষ হলে F9 ছেড়ে দাও অথবা আবার F9 চাপো। নিচের bar নড়লে বুঝবা শোনা যাচ্ছে।")
			setLevel(0.22)
		case "download":
			setStatus("Model download হচ্ছে… বাংলা (Bengali)  45%", "382 / 850 MB  (12.5 MB/s) — একবারই হবে, অপেক্ষা করো")
			setProgress(45)
		case "done":
			setStatus("লেখা বসানো হইছে!", "আসসালামু আলাইকুম বস আমি এখন থেকে শুধু বাংলা আর ইংরেজি ভাষায় স্পষ্টভাবে লিখবো  (না বসলে Ctrl+V চাপো)")
			setTranscript("আসসালামু আলাইকুম বস আমি এখন থেকে শুধু বাংলা আর ইংরেজি ভাষায় স্পষ্টভাবে লিখবো")
		case "selftest":
			demoModelBn, demoModelEn = 1, 0
			setStatus("Test শেষ", "সব ✓ হইলে F9 চেপে ধরে বললেই লেখা হবে।")
			setTranscript("১) মাইক: ✓ শোনা যাচ্ছে (level 0.120)\n২) বাংলা model: ✓ Available আছে, checksum ঠিক\n২) English model: ✗ Available নাই — Download button চাপো\n৩) Engine: ✓ চলতেছে\n৪) নমুনা লেখা: ✓ আসসালামু আলাইকুম বস…")
			refreshModels()
		case "error":
			setStatus("কিছু শোনা যায় নাই", "F9 চেপে ধরে পুরা কথাটা বলো, তারপর ছাড়ো। বাংলা = F9, English = F10।")
		case "models-none":
			demoModelBn, demoModelEn = 0, 0
			setStatus("Model download লাগবে", "নিচে Download button চাপো — progress window-তেই দেখাবে। একবারই হবে।")
			refreshModels()
		case "models-all", "options":
			demoModelBn, demoModelEn = 1, 1
			setStatus("Ready — F9 বাংলা / F10 English", "সব অপশন নিচে: minimize, tray, hotkey/mic বদলানো, pause, restart, update, uninstall।")
			refreshModels()
			refreshOptionLabels()
		case "startup":
			// screenshot state: spinner step visible
			startupSince = time.Now().Add(-3 * time.Second)
			setStartupStep("Engine যাচাই হইতেছে")
			setStatus("চালু হচ্ছে…", "একটু অপেক্ষা করো।")
		default:
			demoModelBn, demoModelEn = 1, 0
			setStatus("Ready — F9 বাংলা / F10 English", "Cursor যেখানে রাখবা লেখা সেখানে বসবে। F9 চেপে ধরে বলো, ছেড়ে দিলেই লেখা।")
			refreshModels()
		}
		redrawAll()
	} else {
		// keyboard hook on THIS (locked) thread, which pumps below
		hInst, _, _ := pGetModuleHandleW.Call(0)
		h, _, _ := pSetWindowsHookExW.Call(13, hookCallback(), hInst, 0)
		hookHandle = h
		if h == 0 {
			logLine("HOOK failed, falling back to RegisterHotKey toggle")
			pRegisterHotKey.Call(hwndMain, hotBn, modNoRepeat, uintptr(settingHotBn))
			pRegisterHotKey.Call(hwndMain, hotEn, modNoRepeat, uintptr(settingHotEn))
			pRegisterHotKey.Call(hwndMain, hotBnAlt, modControl|modAlt|modNoRepeat, 'B')
			pRegisterHotKey.Call(hwndMain, hotEnAlt, modControl|modAlt|modNoRepeat, 'E')
		} else {
			logLine("HOOK installed")
		}

		setStatus("চালু হচ্ছে…", "একটু অপেক্ষা করো।")
		startModelChecker()
		refreshMicCacheAsync()
		safeGo("startup", func() {
			defer setStartupStep("")
			ctx := registerCancel("startup model check")
			defer clearCancel()

			setStartupStep("Desktop icon / autostart দেখতেছি")
			firstRunSetup()
			registerUninstallEntry()
			if settingFirstRunDone {
				settingAutostart = autostartEnabled()
			}
			postUI(wmStatusUpdate)
			if hChkAutostart != 0 {
				v := uintptr(0)
				if settingAutostart {
					v = 1
				}
				pSendMessageW.Call(hChkAutostart, bmSetCheck, v, 0)
			}

			setStartupStep("Engine বের করতেছি")
			dir := appDir()
			engine, err := enginePath(dir)
			if err != nil {
				setStatus("Error হইছে", err.Error()+" — Test করো চাপো, log পাঠাও।")
				return
			}
			setStartupStep("Engine যাচাই হইতেছে")
			if err := engineProbe(ctx, engine); err != nil {
				setStatus("Engine চলতেছে না!", err.Error()+" — Test করো চাপো, log পাঠাও।")
				logLine("STARTUP engine probe failed %v", err)
				postUI(wmShowWindow)
				return
			}
			setStartupStep("বাংলা model দেখতেছি")
			mu.Lock()
			busy = true
			mu.Unlock()
			_, err = ensureModelCtx(ctx, dir, models["bn"])
			mu.Lock()
			busy = false
			mu.Unlock()
			invalidateModelCache()
			postUI(wmStatusUpdate)
			if err != nil {
				setStatus("বাংলা model download হইলো না", err.Error()+" — internet দেখে Download button চাপো।")
				setProgress(-1)
				beep(250, 350)
				return
			}
			enNote := ""
			if !modelAvailable("en") {
				enNote = " English model প্রথম F10-এ download হবে।"
			}
			logLine("STARTUP ready in %s", time.Since(startupSince).Round(time.Millisecond))
			setStatus("Ready — F9 বাংলা / F10 English",
				"v"+appVersion+" চলতেছে। Cursor যেখানে রাখবা লেখা সেখানে বসবে। F9 চেপে ধরে বলো, ছেড়ে দিলেই লেখা।"+enNote)
			beep(990, 100)
		})
	}

	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	logLine("EXIT message loop ended")
}
