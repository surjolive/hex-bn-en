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
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

//go:embed engine/transcribe-cli.exe
var engineExe []byte

func ensureEngine(dir string) (string, error) {
	p := filepath.Join(dir, "transcribe-cli.exe")
	if st, err := os.Stat(p); err == nil && st.Size() == int64(len(engineExe)) {
		return p, nil
	}
	return p, os.WriteFile(p, engineExe, 0o755)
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

	pRegisterClassExW    = user32.NewProc("RegisterClassExW")
	pCreateWindowExW     = user32.NewProc("CreateWindowExW")
	pDefWindowProcW      = user32.NewProc("DefWindowProcW")
	pGetMessageW         = user32.NewProc("GetMessageW")
	pTranslateMessage    = user32.NewProc("TranslateMessage")
	pDispatchMessageW    = user32.NewProc("DispatchMessageW")
	pRegisterHotKey      = user32.NewProc("RegisterHotKey")
	pLoadIconW           = user32.NewProc("LoadIconW")
	pLoadCursorW         = user32.NewProc("LoadCursorW")
	pGetCursorPos        = user32.NewProc("GetCursorPos")
	pCreatePopupMenu     = user32.NewProc("CreatePopupMenu")
	pAppendMenuW         = user32.NewProc("AppendMenuW")
	pTrackPopupMenu      = user32.NewProc("TrackPopupMenu")
	pDestroyMenu         = user32.NewProc("DestroyMenu")
	pSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	pGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	pGetWindowTextW      = user32.NewProc("GetWindowTextW")
	pPostQuitMessage     = user32.NewProc("PostQuitMessage")
	pPostMessageW        = user32.NewProc("PostMessageW")
	pSendMessageW        = user32.NewProc("SendMessageW")
	pShowWindow          = user32.NewProc("ShowWindow")
	pSetWindowTextW      = user32.NewProc("SetWindowTextW")
	pSetWindowPos        = user32.NewProc("SetWindowPos")
	pFindWindowW         = user32.NewProc("FindWindowW")
	pMessageBoxW         = user32.NewProc("MessageBoxW")
	pOpenClipboard       = user32.NewProc("OpenClipboard")
	pCloseClipboard      = user32.NewProc("CloseClipboard")
	pEmptyClipboard      = user32.NewProc("EmptyClipboard")
	pGetClipboardData    = user32.NewProc("GetClipboardData")
	pSetClipboardData    = user32.NewProc("SetClipboardData")
	pSendInput           = user32.NewProc("SendInput")
	pSetWindowsHookExW   = user32.NewProc("SetWindowsHookExW")
	pCallNextHookEx      = user32.NewProc("CallNextHookEx")
	pUnhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	pGetAsyncKeyState    = user32.NewProc("GetAsyncKeyState")
	pGetSystemMetrics    = user32.NewProc("GetSystemMetrics")
	pEnableWindow        = user32.NewProc("EnableWindow")
	pRedrawWindow        = user32.NewProc("RedrawWindow")

	pGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
	pCreateMutexW     = kernel32.NewProc("CreateMutexW")
	pGetLastError     = kernel32.NewProc("GetLastError")
	pGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	pGlobalLock       = kernel32.NewProc("GlobalLock")
	pGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	pGlobalSize       = kernel32.NewProc("GlobalSize")
	pBeep             = kernel32.NewProc("Beep")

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

	menuOpen = 1000
	menuBn   = 1001
	menuEn   = 1002
	menuExit = 1003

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
			"\nautostart="+b(settingAutostart)+"\nfirstrun="+b(settingFirstRunDone)+"\n"), 0o644)
}

func beep(freq, ms uintptr) {
	if settingBeep {
		go pBeep.Call(freq, ms)
	}
}

// ---------- GUI state ----------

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
		postUI(wmLevelUpdate)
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
	trayTip("Hex Dictate — " + title)
	refreshModels()
}

// demoModelOverride: -1 = real check, 0 = force not available,
// 1 = force available (screenshots/tests).
var demoModelBn, demoModelEn = -1, -1

func modelAvailable(lang string) bool {
	if lang == "bn" && demoModelBn >= 0 {
		return demoModelBn == 1
	}
	if lang == "en" && demoModelEn >= 0 {
		return demoModelEn == 1
	}
	_, ok := modelPresent(appDir(), models[lang])
	return ok
}

// refreshModels shows, for each model, "Available আছে ✓" or
// "Available নাই" + a Download button (disabled once ready).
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
	go func() {
		defer func() {
			mu.Lock()
			busy = false
			mu.Unlock()
			postUI(wmStatusUpdate)
		}()
		if _, err := ensureModel(appDir(), models[lang]); err != nil {
			setStatus("Model download হইলো না", err.Error()+" — internet দেখে আবার Download চাপো।")
			setProgress(-1)
			beep(250, 350)
			return
		}
		setStatus(models[lang].name+" model Available আছে ✓",
			"Ready — F9 বাংলা / F10 English। Cursor যেখানে, লেখা সেখানে।")
		beep(990, 100)
	}()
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
	busy               bool // transcribing or downloading
	recLang            string
	startedByThisPress bool
	pressTime          time.Time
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
			uintptr(unsafe.Pointer(&h)), uintptr(0xFFFFFFFF), // WAVE_MAPPER
			uintptr(unsafe.Pointer(&format)), 0, 0, 0)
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

func startRecording(lang string, byPress bool) {
	mu.Lock()
	if recording || busy {
		mu.Unlock()
		beep(300, 120)
		if busy {
			setStatus("একটু অপেক্ষা করো…", "আগের কাজ শেষ হইতেছে (download / লেখা বানানো)।")
		}
		return
	}
	mu.Unlock()

	devs, _, _ := pWaveInGetNumDevs.Call()
	logLine("MIC devices=%d", devs)
	rec, errCode := tryOpenMic()
	if rec == nil {
		setStatus("মাইক খুলতে পারলাম না!",
			"Windows Settings → Privacy & security → Microphone → অনুমতি ON করো। তারপর আবার F9 চাপো।")
		logLine("MIC FAILED code=%d devices=%d", errCode, devs)
		beep(250, 350)
		showMainWindow()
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
	recording = true
	recLang = lang
	startedByThisPress = byPress
	pressTime = time.Now()
	curRec = rec
	session++
	mySession := session
	mu.Unlock()

	name := models[lang].name
	key := "F9"
	if lang == "en" {
		key = "F10"
	}
	setStatus("Recording… "+name+" বলো",
		"শেষ হলে "+key+" ছেড়ে দাও (চেপে ধরে থাকলে) অথবা আবার "+key+" চাপো। নিচের bar নড়লে বুঝবা শোনা যাচ্ছে।")
	logLine("REC start lang=%s byPress=%v", lang, byPress)
	beep(880, 120)
	if hwndMain != 0 {
		pShowWindow.Call(hwndMain, swShowNoActivate)
	}
	go func() {
		time.Sleep((maxSeconds - 2) * time.Second)
		mu.Lock()
		still := recording && session == mySession
		mu.Unlock()
		if still {
			stopRecording()
		}
	}()
}

func stopRecording() {
	mu.Lock()
	if !recording {
		mu.Unlock()
		return
	}
	rec := curRec
	lang := recLang
	recording = false
	startedByThisPress = false
	busy = true
	mu.Unlock()

	// stop + drain buffers BEFORE reset (old build read
	// dwBytesRecorded after waveInReset, which can lose the audio)
	pWaveInStop.Call(rec.h)
	time.Sleep(250 * time.Millisecond)
	rec.pcmMu.Lock()
	rec.stopped = true
	rec.pcmMu.Unlock()
	close(rec.done)
	time.Sleep(50 * time.Millisecond)
	// final drain of any done buffers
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
	logLine("REC stop lang=%s secs=%.1f maxRMS=%.4f bytes=%d", lang, secs, rec.maxRMS, len(pcm))
	go processRecording(lang, pcm, rec.rate, rec.channels, secs, rec.maxRMS)
}

func processRecording(lang string, pcm []byte, rate, channels int, secs, maxRMS float64) {
	defer func() {
		mu.Lock()
		busy = false
		mu.Unlock()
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
	modelPath, err := ensureModel(dir, m) // visible download if needed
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
	text, err := transcribe(engine, modelPath, m, wav)
	if err != nil {
		setStatus("লেখা বানানো গেল না", err.Error())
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
			if t2, err2 := transcribe(engine, filepath.Join(dir, "models", models[other].file), models[other], wav); err2 == nil && t2 != "" {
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
	act := decideKey(recording, startedByThisPress, busy, down, held)
	logLine("KEY lang=%s down=%v heldMs=%d recording=%v busy=%v action=%d", lang, down, held, recording, busy, act)
	mu.Unlock()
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
	isRec, isBusy := recording, busy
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

func hookProc(code int32, wParam, lParam uintptr) uintptr {
	if code >= 0 && lParam != 0 {
		ks := (*kbdHookStruct)(unsafe.Pointer(lParam))
		down := wParam == 0x0100 || wParam == 0x0104 // WM_KEYDOWN / WM_SYSKEYDOWN
		up := wParam == 0x0101 || wParam == 0x0105
		if down || up {
			lang := ""
			switch ks.vkCode {
			case vkF9:
				lang = "bn"
			case vkF10:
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

// ---------- tray ----------

func trayIcon(tip, info string) {
	if hwndMain == 0 {
		return
	}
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
	pShellNotifyIconW.Call(1, uintptr(unsafe.Pointer(&nid)))
	pShellNotifyIconW.Call(0, uintptr(unsafe.Pointer(&nid)))
}

func trayTip(tip string) {
	if len([]rune(tip)) > 120 {
		tip = string([]rune(tip)[:120])
	}
	trayIcon(tip, "")
}

func trayBalloon(info string) { trayIcon("Hex Dictate — F9 বাংলা / F10 English", info) }

func trayRemove() {
	var nid notifyIconData
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwndMain
	nid.uID = 1
	pShellNotifyIconW.Call(2, uintptr(unsafe.Pointer(&nid)))
}

func showTrayMenu() {
	menu, _, _ := pCreatePopupMenu.Call()
	pAppendMenuW.Call(menu, 0, menuOpen, uintptr(unsafe.Pointer(u16("Open / খোলো"))))
	pAppendMenuW.Call(menu, 0, menuBn, uintptr(unsafe.Pointer(u16("বাংলা বলো (F9)"))))
	pAppendMenuW.Call(menu, 0, menuEn, uintptr(unsafe.Pointer(u16("Speak English (F10)"))))
	pAppendMenuW.Call(menu, 0x800, 0, 0)
	pAppendMenuW.Call(menu, 0, menuExit, uintptr(unsafe.Pointer(u16("Exit / পুরোপুরি বন্ধ করো"))))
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

func child(class, text string, style uintptr, x, y, w, h int, id uintptr, font uintptr) uintptr {
	hwnd, _, _ := pCreateWindowExW.Call(0,
		uintptr(unsafe.Pointer(u16(class))),
		uintptr(unsafe.Pointer(u16(text))),
		wsChild|wsVisible|style,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		hwndMain, id, 0, 0)
	if font != 0 {
		pSendMessageW.Call(hwnd, 0x0030, font, 1) // WM_SETFONT
	}
	return hwnd
}

var bgBrush uintptr

func wndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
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
		case idBtnDlBn:
			downloadModelBtn("bn")
		case idBtnDlEn:
			downloadModelBtn("en")
		case idBtnDesktop:
			if _, err := createDesktopShortcut(); err == nil {
				setStatus("Desktop icon বানানো হইছে!",
					"Desktop-এ \"Hex Dictate (বাংলা-English)\" icon-এ click করলেই চলবে।")
				trayBalloon("Desktop icon বানানো হইছে — Desktop থেকে click করলেই Hex Dictate চলবে।")
			} else {
				setStatus("Desktop icon বানানো গেল না", err.Error())
			}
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
		case menuExit:
			quitting = true
			trayRemove()
			if hookHandle != 0 {
				pUnhookWindowsHookEx.Call(hookHandle)
			}
			pPostQuitMessage.Call(0)
		}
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

	const W, H = 540, 592
	sw, _, _ := pGetSystemMetrics.Call(0)
	sh, _, _ := pGetSystemMetrics.Call(1)
	x := int(sw) - W - 24
	y := int(sh) - H - 70
	if x < 0 {
		x = 40
	}
	if y < 0 {
		y = 40
	}
	exStyle := uintptr(wsExToolWindow)
	if settingTopmost {
		exStyle |= wsExTopmost
	}
	hwnd, _, _ := pCreateWindowExW.Call(exStyle,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(u16("Hex Dictate — বাংলা + English"))),
		wsPopup|wsCaption|wsSysMenu|wsMinimizeBox,
		uintptr(x), uintptr(y), W, H, 0, 0, hInst, 0)
	hwndMain = hwnd

	fTitle := makeFont(22, true)
	fStatus := makeFont(19, true)
	fNormal := makeFont(15, false)
	fSmall := makeFont(13, false)

	child("STATIC", "Hex Dictate — মুখে বলো, লেখা হবে", ssLeft, 18, 12, 500, 30, 0, fTitle)
	hStatus = child("STATIC", uiTitle, ssLeft, 18, 48, 500, 28, 0, fStatus)
	hDetail = child("STATIC", uiDetail, ssLeft, 18, 78, 500, 44, 0, fNormal)
	hProgress = child("msctls_progress32", "", 0, 18, 124, 500, 20, 0, 0)
	pSendMessageW.Call(hProgress, pbmSetRange, 0, uintptr(100<<16))
	pShowWindow.Call(hProgress, swHide)
	child("STATIC", "মাইক level (বললে bar নড়বে):", ssLeft, 18, 150, 500, 20, 0, fSmall)
	hLevel = child("msctls_progress32", "", 0, 18, 172, 500, 16, 0, 0)
	pSendMessageW.Call(hLevel, pbmSetRange, 0, uintptr(100<<16))

	hBtnBn = child("BUTTON", "বাংলা বলো  (F9)", bsPushButton|wsTabStop, 18, 200, 245, 44, idBtnBn, fStatus)
	hBtnEn = child("BUTTON", "Speak English  (F10)", bsPushButton|wsTabStop, 275, 200, 245, 44, idBtnEn, fStatus)

	hTranscript = child("STATIC", "শেষ লেখা: "+uiTranscript, ssLeft|wsBorder, 18, 256, 500, 62, 0, fNormal)

	child("STATIC", "Model অবস্থা:", ssLeft, 18, 326, 200, 20, 0, fSmall)
	hModelBn = child("STATIC", "বাংলা model: …", ssLeft, 18, 348, 340, 24, 0, fNormal)
	hBtnDlBn = child("BUTTON", "Download করো", bsPushButton, 368, 346, 150, 28, idBtnDlBn, fSmall)
	hModelEn = child("STATIC", "English model: …", ssLeft, 18, 382, 340, 24, 0, fNormal)
	hBtnDlEn = child("BUTTON", "Download করো", bsPushButton, 368, 380, 150, 28, idBtnDlEn, fSmall)

	child("STATIC", "কীভাবে: যেখানে লিখতে চাও cursor রাখো (browser / Notepad)।\nF9 চেপে ধরে বাংলা বলো, ছেড়ে দিলেই লেখা বসবে। English = F10।\nঅথবা একবার চাপো, বলো, আবার চাপো। Backup: Ctrl+Alt+B / Ctrl+Alt+E।\nWindow বন্ধ (X) করলে tray-তে চলতে থাকবে। পুরোপুরি বন্ধ: tray → Exit।",
		ssLeft, 18, 416, 500, 78, 0, fSmall)

	hChkTopmost = child("BUTTON", "Window সবসময় উপরে", bsAutoCheckBox, 18, 498, 200, 22, idChkTopmost, fSmall)
	hChkBeep = child("BUTTON", "Beep শব্দ", bsAutoCheckBox, 228, 498, 110, 22, idChkBeep, fSmall)
	child("BUTTON", "Log খোলো", bsPushButton, 348, 494, 82, 28, idBtnLog, fSmall)
	child("BUTTON", "Tray-তে লুকাও", bsPushButton, 438, 494, 100, 28, idBtnHide, fSmall)
	hChkAutostart = child("BUTTON", "Windows চালু হইলে automatic run", bsAutoCheckBox, 18, 530, 320, 24, idChkAutostart, fSmall)
	child("BUTTON", "Desktop icon বানাও", bsPushButton, 348, 528, 170, 30, idBtnDesktop, fSmall)
	if settingTopmost {
		pSendMessageW.Call(hChkTopmost, bmSetCheck, 1, 0)
	}
	if settingBeep {
		pSendMessageW.Call(hChkBeep, bmSetCheck, 1, 0)
	}
	if settingAutostart {
		pSendMessageW.Call(hChkAutostart, bmSetCheck, 1, 0)
	}
}

func runDictation() {
	loadSettings()
	installStatusHooks()

	// --demo <state>: show GUI in a given state (screenshots/tests)
	demo := ""
	for i, a := range os.Args {
		if a == "--demo" && i+1 < len(os.Args) {
			demo = os.Args[i+1]
		}
	}
	demoMode = demo != ""
	startInTray := false
	for _, a := range os.Args {
		if a == "--tray" || a == "--minimized" {
			startInTray = true
		}
	}

	if !demoMode {
		pCreateMutexW.Call(0, 1, uintptr(unsafe.Pointer(u16("HexDictateSingleInstance"))))
		if e, _, _ := pGetLastError.Call(); e == 183 {
			// already running: just bring its window to front
			if h, _, _ := pFindWindowW.Call(uintptr(unsafe.Pointer(u16("HexDictateWindow"))), 0); h != 0 {
				pPostMessageW.Call(h, wmShowWindow, 0, 0)
			}
			logLine("SINGLE-INSTANCE: already running, focused existing window")
			return
		}
	}

	if !demoMode {
		// checkbox shows real registry state; first run turns it ON
		if settingFirstRunDone {
			settingAutostart = autostartEnabled()
		}
	}
	createMainWindow()
	if startInTray && !demoMode {
		logLine("START in tray (--tray)")
	} else {
		pShowWindow.Call(hwndMain, swShow)
	}
	trayIcon("Hex Dictate — F9 বাংলা / F10 English", "")
	if startInTray && !demoMode {
		trayBalloon("Hex Dictate tray-তে চালু হইছে। F9 বাংলা / F10 English — cursor যেখানে, লেখা সেখানে।")
	}
	refreshUI()
	if !demoMode {
		firstRunSetup()
		refreshUI()
	}
	logLine("GUI shown demo=%q", demo)

	if demoMode {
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
		case "error":
			setStatus("কিছু শোনা যায় নাই", "F9 চেপে ধরে পুরা কথাটা বলো, তারপর ছাড়ো। বাংলা = F9, English = F10।")
		case "models-none":
			demoModelBn, demoModelEn = 0, 0
			setStatus("Model download লাগবে", "নিচে Download button চাপো — progress window-তেই দেখাবে। একবারই হবে।")
			refreshModels()
		case "models-all":
			demoModelBn, demoModelEn = 1, 1
			setStatus("Ready — F9 বাংলা / F10 English", "দুইটা model-ই Available আছে ✓। Cursor যেখানে রাখবা লেখা সেখানে বসবে।")
			refreshModels()
		default: // ready: bn available, en not (both states visible)
			demoModelBn, demoModelEn = 1, 0
			setStatus("Ready — F9 বাংলা / F10 English", "Cursor যেখানে রাখবা লেখা সেখানে বসবে। F9 চেপে ধরে বলো, ছেড়ে দিলেই লেখা।")
			refreshModels()
		}
	} else {
		// keyboard hook: sees key DOWN and UP (hold + tap both work)
		hInst, _, _ := pGetModuleHandleW.Call(0)
		h, _, _ := pSetWindowsHookExW.Call(13, syscall.NewCallback(hookProc), hInst, 0)
		hookHandle = h
		if h == 0 {
			logLine("HOOK failed, falling back to RegisterHotKey toggle")
			pRegisterHotKey.Call(hwndMain, hotBn, modNoRepeat, vkF9)
			pRegisterHotKey.Call(hwndMain, hotEn, modNoRepeat, vkF10)
			pRegisterHotKey.Call(hwndMain, hotBnAlt, modControl|modAlt|modNoRepeat, 'B')
			pRegisterHotKey.Call(hwndMain, hotEnAlt, modControl|modAlt|modNoRepeat, 'E')
		} else {
			logLine("HOOK installed")
		}

		setStatus("চালু হচ্ছে…", "একটু অপেক্ষা করো।")
		go func() {
			dir := appDir()
			if _, err := enginePath(dir); err != nil {
				setStatus("Error হইছে", err.Error())
				return
			}
			mu.Lock()
			busy = true
			mu.Unlock()
			_, err := ensureModel(dir, models["bn"]) // visible progress
			mu.Lock()
			busy = false
			mu.Unlock()
			if err != nil {
				setStatus("বাংলা model download হইলো না", err.Error()+" — internet দেখে app আবার চালাও।")
				setProgress(-1)
				beep(250, 350)
				return
			}
			enNote := ""
			if _, ok := modelPresent(dir, models["en"]); !ok {
				enNote = " English model প্রথম F10-এ download হবে।"
			}
			setStatus("Ready — F9 বাংলা / F10 English",
				"Cursor যেখানে রাখবা লেখা সেখানে বসবে। F9 চেপে ধরে বলো, ছেড়ে দিলেই লেখা।"+enNote)
			beep(990, 100)
		}()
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
}
