//go:build windows

package main

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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

	pRegisterClassExW    = user32.NewProc("RegisterClassExW")
	pCreateWindowExW     = user32.NewProc("CreateWindowExW")
	pDefWindowProcW      = user32.NewProc("DefWindowProcW")
	pGetMessageW         = user32.NewProc("GetMessageW")
	pTranslateMessage    = user32.NewProc("TranslateMessage")
	pDispatchMessageW    = user32.NewProc("DispatchMessageW")
	pRegisterHotKey      = user32.NewProc("RegisterHotKey")
	pLoadIconW           = user32.NewProc("LoadIconW")
	pGetCursorPos        = user32.NewProc("GetCursorPos")
	pCreatePopupMenu     = user32.NewProc("CreatePopupMenu")
	pAppendMenuW         = user32.NewProc("AppendMenuW")
	pTrackPopupMenu      = user32.NewProc("TrackPopupMenu")
	pDestroyMenu         = user32.NewProc("DestroyMenu")
	pSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	pPostQuitMessage     = user32.NewProc("PostQuitMessage")
	pOpenClipboard       = user32.NewProc("OpenClipboard")
	pCloseClipboard      = user32.NewProc("CloseClipboard")
	pEmptyClipboard      = user32.NewProc("EmptyClipboard")
	pGetClipboardData    = user32.NewProc("GetClipboardData")
	pSetClipboardData    = user32.NewProc("SetClipboardData")
	pSendInput           = user32.NewProc("SendInput")

	pGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")
	pCreateMutexW       = kernel32.NewProc("CreateMutexW")
	pGetLastError       = kernel32.NewProc("GetLastError")
	pGlobalAlloc        = kernel32.NewProc("GlobalAlloc")
	pGlobalLock         = kernel32.NewProc("GlobalLock")
	pGlobalUnlock       = kernel32.NewProc("GlobalUnlock")
	pGlobalSize         = kernel32.NewProc("GlobalSize")
	pBeep               = kernel32.NewProc("Beep")
	pSetConsoleOutputCP = kernel32.NewProc("SetConsoleOutputCP")
	pSetConsoleTitleW   = kernel32.NewProc("SetConsoleTitleW")

	pWaveInOpen          = winmm.NewProc("waveInOpen")
	pWaveInPrepareHeader = winmm.NewProc("waveInPrepareHeader")
	pWaveInUnprepare     = winmm.NewProc("waveInUnprepareHeader")
	pWaveInAddBuffer     = winmm.NewProc("waveInAddBuffer")
	pWaveInStart         = winmm.NewProc("waveInStart")
	pWaveInStop          = winmm.NewProc("waveInStop")
	pWaveInReset         = winmm.NewProc("waveInReset")
	pWaveInClose         = winmm.NewProc("waveInClose")

	pShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")
)

const (
	wmDestroy       = 0x0002
	wmCommand       = 0x0111
	wmHotkey        = 0x0312
	wmTray          = 0x8001 // WM_APP+1
	wmRButtonUp     = 0x0205
	wmLButtonDblClk = 0x0203

	modAlt      = 0x0001
	modControl  = 0x0002
	modNoRepeat = 0x4000

	vkF9  = 0x78
	vkF10 = 0x79

	hotBn    = 1 // F9
	hotEn    = 2 // F10
	hotBnAlt = 3 // Ctrl+Alt+B
	hotEnAlt = 4 // Ctrl+Alt+E

	menuBn   = 1001
	menuEn   = 1002
	menuExit = 1003

	cfUnicodeText = 13
	gmemMoveable  = 0x0002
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

func u16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func copyUTF16(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	copy(dst, u)
}

func beep(freq, ms uintptr) { pBeep.Call(freq, ms) }

// ---------- dictation state ----------

var (
	mu        sync.Mutex
	recording bool
	busy      bool
	recLang   string
	recHandle uintptr
	recBuf    []byte
	recHdr    waveHdr
	session   int
	hwndMain  uintptr
)

const maxSeconds = 120

func startRecording(lang string) {
	mu.Lock()
	defer mu.Unlock()
	if recording || busy {
		go beep(300, 120)
		return
	}
	format := waveFormatEx{
		wFormatTag: 1, nChannels: 1, nSamplesPerSec: 16000,
		nAvgBytesPerSec: 32000, nBlockAlign: 2, wBitsPerSample: 16,
	}
	var h uintptr
	r, _, _ := pWaveInOpen.Call(
		uintptr(unsafe.Pointer(&h)), uintptr(0xFFFFFFFF), // WAVE_MAPPER
		uintptr(unsafe.Pointer(&format)), 0, 0, 0)
	if r != 0 {
		fmt.Println("Microphone open failed (code", r, "). Check mic permission: Settings > Privacy > Microphone.")
		fmt.Println("মাইক খুলতে পারলাম না। Settings > Privacy > Microphone-এ অনুমতি দিন।")
		go beep(250, 300)
		return
	}
	recBuf = make([]byte, 16000*2*maxSeconds)
	recHdr = waveHdr{lpData: &recBuf[0], dwBufferLength: uint32(len(recBuf))}
	pWaveInPrepareHeader.Call(h, uintptr(unsafe.Pointer(&recHdr)), unsafe.Sizeof(recHdr))
	pWaveInAddBuffer.Call(h, uintptr(unsafe.Pointer(&recHdr)), unsafe.Sizeof(recHdr))
	pWaveInStart.Call(h)

	recording = true
	recLang = lang
	recHandle = h
	session++
	mySession := session
	name := models[lang].name
	fmt.Printf("\n🔴 Recording %s... speak now, press the key again to finish.\n", name)
	fmt.Println("   বলুন, শেষ হলে আবার একই key চাপুন। লেখা cursor-এর জায়গায় বসে যাবে।")
	trayTip("Hex Dictate — recording " + name + "… press key again to finish")
	go beep(880, 120)
	go func() { // safety auto-stop just before the buffer fills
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
	h := recHandle
	lang := recLang
	pWaveInStop.Call(h)
	pWaveInReset.Call(h)
	recorded := int(recHdr.dwBytesRecorded)
	pWaveInUnprepare.Call(h, uintptr(unsafe.Pointer(&recHdr)), unsafe.Sizeof(recHdr))
	pWaveInClose.Call(h)
	pcm := make([]byte, recorded)
	copy(pcm, recBuf[:recorded])
	recording = false
	busy = true
	mu.Unlock()

	go beep(660, 120)
	secs := float64(recorded) / 32000
	fmt.Printf("⏳ Writing your words (%.1fs of speech)... / লেখা হচ্ছে...\n", secs)
	trayTip("Hex Dictate — writing…")
	go func() {
		defer func() {
			mu.Lock()
			busy = false
			mu.Unlock()
			trayTip("Hex Dictate — F9 বাংলা / F10 English")
		}()
		if secs < 0.4 {
			fmt.Println("Too short, nothing heard. / খুব ছোট, কিছু শুনি নাই।")
			return
		}
		dir := appDir()
		engine, err := enginePath(dir)
		if err != nil {
			fmt.Println("Error:", err)
			return
		}
		m := models[lang]
		modelPath, err := ensureModel(dir, m)
		if err != nil {
			fmt.Println("Error:", err)
			return
		}
		wav := filepath.Join(dir, "dictate-16k.wav")
		if err := writeFloatWAV(wav, pcm); err != nil {
			fmt.Println("Error:", err)
			return
		}
		start := time.Now()
		text, err := transcribe(engine, modelPath, m, wav)
		if err != nil {
			fmt.Println("Error:", err)
			go beep(250, 300)
			return
		}
		fmt.Printf("✍️  %s   (%.1fs)\n", text, time.Since(start).Seconds())
		if err := pasteText(text + " "); err != nil {
			fmt.Println("Paste failed, text is on the clipboard — press Ctrl+V. / Ctrl+V চাপুন।")
			setClipboard(text + " ")
		}
		go beep(990, 100)
	}()
}

func toggle(lang string) {
	mu.Lock()
	isRec := recording
	mu.Unlock()
	if isRec {
		stopRecording()
	} else {
		startRecording(lang)
	}
}

// ---------- clipboard + paste into the focused app ----------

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
	n := int(size) / 2
	u := unsafe.Slice((*uint16)(unsafe.Pointer(p)), n)
	s := syscall.UTF16ToString(u)
	return s, true
}

func setClipboard(text string) bool {
	u, err := syscall.UTF16FromString(text)
	if err != nil {
		return false
	}
	if r, _, _ := pOpenClipboard.Call(0); r == 0 {
		return false
	}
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
	r, _, _ := pSetClipboardData.Call(cfUnicodeText, h)
	return r != 0
}

// pasteText puts text on the clipboard, sends Ctrl+V to whatever app
// has focus (browser, Notepad, anywhere), then restores the old
// clipboard contents.
func pasteText(text string) error {
	old, hadOld := getClipboard()
	if !setClipboard(text) {
		return fmt.Errorf("clipboard busy")
	}
	time.Sleep(60 * time.Millisecond)
	sendCtrlV()
	time.Sleep(350 * time.Millisecond) // let the app read the clipboard
	if hadOld {
		setClipboard(old)
	}
	return nil
}

func sendCtrlV() {
	// 4 INPUT records (40 bytes each on x64): Ctrl down, V down, V up, Ctrl up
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

// ---------- tray icon ----------

func trayIcon(tip string, info string) {
	var nid notifyIconData
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwndMain
	nid.uID = 1
	nid.uFlags = 0x1 | 0x2 | 0x4 // MESSAGE | ICON | TIP
	nid.uCallbackMessage = wmTray
	icon, _, _ := pLoadIconW.Call(0, 32512) // IDI_APPLICATION
	nid.hIcon = icon
	copyUTF16(nid.szTip[:], tip)
	if info != "" {
		nid.uFlags |= 0x10 // INFO (balloon)
		copyUTF16(nid.szInfo[:], info)
		copyUTF16(nid.szInfoTitle[:], "Hex Dictate — বাংলা + English")
		nid.dwInfoFlags = 1 // NIIF_INFO
	}
	pShellNotifyIconW.Call(1, uintptr(unsafe.Pointer(&nid))) // NIM_MODIFY; falls back below
	pShellNotifyIconW.Call(0, uintptr(unsafe.Pointer(&nid))) // NIM_ADD (no-op if exists)
}

func trayTip(tip string) { trayIcon(tip, "") }

func trayRemove() {
	var nid notifyIconData
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwndMain
	nid.uID = 1
	pShellNotifyIconW.Call(2, uintptr(unsafe.Pointer(&nid))) // NIM_DELETE
}

func showTrayMenu() {
	menu, _, _ := pCreatePopupMenu.Call()
	pAppendMenuW.Call(menu, 0, menuBn, uintptr(unsafe.Pointer(u16("বাংলা বলুন (F9)"))))
	pAppendMenuW.Call(menu, 0, menuEn, uintptr(unsafe.Pointer(u16("Speak English (F10)"))))
	pAppendMenuW.Call(menu, 0x800, 0, 0) // separator
	pAppendMenuW.Call(menu, 0, menuExit, uintptr(unsafe.Pointer(u16("Exit / বন্ধ করুন"))))
	var pt struct{ x, y int32 }
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	pSetForegroundWindow.Call(hwndMain)
	pTrackPopupMenu.Call(menu, 0x0002, uintptr(pt.x), uintptr(pt.y), 0, hwndMain, 0) // TPM_RIGHTBUTTON
	pDestroyMenu.Call(menu)
}

// ---------- window + main loop ----------

func wndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmHotkey:
		switch wParam {
		case hotBn, hotBnAlt:
			toggle("bn")
		case hotEn, hotEnAlt:
			toggle("en")
		}
		return 0
	case wmTray:
		if lParam == wmRButtonUp {
			showTrayMenu()
		} else if lParam == wmLButtonDblClk {
			toggle("bn")
		}
		return 0
	case wmCommand:
		switch wParam & 0xFFFF {
		case menuBn:
			toggle("bn")
		case menuEn:
			toggle("en")
		case menuExit:
			trayRemove()
			pPostQuitMessage.Call(0)
		}
		return 0
	case wmDestroy:
		trayRemove()
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return r
}

func runDictation() {
	pSetConsoleOutputCP.Call(65001)
	pSetConsoleTitleW.Call(uintptr(unsafe.Pointer(u16("Hex Dictate — বাংলা + English"))))

	// single instance
	pCreateMutexW.Call(0, 1, uintptr(unsafe.Pointer(u16("HexDictateSingleInstance"))))
	if e, _, _ := pGetLastError.Call(); e == 183 { // ERROR_ALREADY_EXISTS
		fmt.Println("Hex Dictate is already running (look at the tray icon). / আগেই চলতেছে, tray icon দেখুন।")
		time.Sleep(3 * time.Second)
		return
	}

	fmt.Println("==============================================")
	fmt.Println("  Hex Dictate — LIVE DICTATION / মুখে বলুন, লেখা হবে")
	fmt.Println("  Bengali + English only / শুধু বাংলা আর English")
	fmt.Println("==============================================")
	fmt.Println()
	fmt.Println("  F9  = বাংলা বলুন   (আবার F9 = শেষ, লেখা cursor-এ বসবে)")
	fmt.Println("  F10 = Speak English (F10 again = done, text goes to cursor)")
	fmt.Println("  Backup: Ctrl+Alt+B = বাংলা,  Ctrl+Alt+E = English")
	fmt.Println()
	fmt.Println("Browser, Notepad, যেকোনো জায়গায় cursor রেখে key চাপুন,")
	fmt.Println("কথা বলুন, আবার key চাপুন — লেখা ওখানেই বসে যাবে।")
	fmt.Println("Put the cursor anywhere, press the key, speak, press again.")
	fmt.Println("This window can be minimized. Tray icon: right-click = menu.")
	fmt.Println()

	dir := appDir()
	for _, lang := range []string{"bn", "en"} {
		p := filepath.Join(dir, "models", models[lang].file)
		if st, err := os.Stat(p); err != nil || st.Size() <= 100<<20 {
			fmt.Printf("Note: %s model not downloaded yet — first use downloads it once (~%d MB).\n",
				models[lang].name, models[lang].sizeMB)
		}
	}
	if _, err := enginePath(dir); err != nil {
		fmt.Println("Engine error:", err)
	}

	hInst, _, _ := pGetModuleHandleW.Call(0)
	className := u16("HexDictateWindow")
	wc := wndClassEx{
		cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     hInst,
		lpszClassName: className,
	}
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	hwnd, _, _ := pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(u16("Hex Dictate"))), 0,
		0, 0, 0, 0, 0, 0, hInst, 0)
	hwndMain = hwnd

	okBn, _, _ := pRegisterHotKey.Call(hwnd, hotBn, modNoRepeat, vkF9)
	okEn, _, _ := pRegisterHotKey.Call(hwnd, hotEn, modNoRepeat, vkF10)
	pRegisterHotKey.Call(hwnd, hotBnAlt, modControl|modAlt|modNoRepeat, 'B')
	pRegisterHotKey.Call(hwnd, hotEnAlt, modControl|modAlt|modNoRepeat, 'E')
	if okBn == 0 || okEn == 0 {
		fmt.Println("Warning: F9/F10 is used by another app — use Ctrl+Alt+B / Ctrl+Alt+E.")
		fmt.Println("সতর্কতা: F9/F10 অন্য app নিয়ে নিছে — Ctrl+Alt+B / Ctrl+Alt+E ব্যবহার করুন।")
	}

	trayIcon("Hex Dictate — F9 বাংলা / F10 English",
		"Ready! F9 = বাংলা বলুন, F10 = Speak English. Cursor যেখানে, লেখা সেখানে।")
	fmt.Println("✅ Ready. / তৈরি। F9 বাংলা, F10 English.")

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
