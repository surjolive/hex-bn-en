package main

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestHoldToTalk(t *testing.T) {
	// Boss held F9, said hello, released: down starts, up after hold stops
	if a := decideKey(false, false, false, true, 0); a != actStart {
		t.Fatalf("down: %d", a)
	}
	if a := decideKey(true, true, false, false, 2000); a != actStop {
		t.Fatalf("hold release: %d", a)
	}
}

func TestTapToggle(t *testing.T) {
	if a := decideKey(false, false, false, true, 0); a != actStart {
		t.Fatalf("tap down: %d", a)
	}
	if a := decideKey(true, true, false, false, 120); a != actKeepRecording {
		t.Fatalf("tap release keeps recording: %d", a)
	}
	if a := decideKey(true, false, false, true, 0); a != actStop {
		t.Fatalf("second tap stops: %d", a)
	}
	if a := decideKey(false, false, false, false, 100); a != actNone {
		t.Fatalf("stray up: %d", a)
	}
}

func TestAutoRepeatAndBusy(t *testing.T) {
	if a := decideKey(true, true, false, true, 0); a != actNone {
		t.Fatalf("auto-repeat down while held: %d", a)
	}
	if a := decideKey(false, false, true, true, 0); a != actBusy {
		t.Fatalf("busy: %d", a)
	}
}

func TestRMSAndResample(t *testing.T) {
	silence := make([]byte, 32000)
	if r := rmsLevel(silence); r != 0 {
		t.Fatalf("silence rms %f", r)
	}
	loud := make([]byte, 44100*2*2) // 1s 44.1k stereo
	for i := 0; i < len(loud)/2; i++ {
		binary.LittleEndian.PutUint16(loud[i*2:], uint16(int16(16000*math.Sin(float64(i)/10))))
	}
	if r := rmsLevel(loud); r < 0.2 {
		t.Fatalf("loud rms %f", r)
	}
	out := pcm16To16kMono(loud, 44100, 2)
	if len(out) < 15900 || len(out) > 16100 {
		t.Fatalf("resampled len %d want ~16000", len(out))
	}
}

func TestDesktopShortcutLNK(t *testing.T) {
	data := buildLNK(`C:\Users\Boss\Downloads\hex-dictate.exe`, "",
		`C:\Users\Boss\Downloads`, `C:\Users\Boss\Downloads\hex-dictate.exe`,
		"Hex Dictate")
	if len(data) < 76 || binary.LittleEndian.Uint32(data) != 0x4C {
		t.Fatalf("bad lnk header")
	}
	if got := lnkTarget(data); got != `C:\Users\Boss\Downloads\hex-dictate.exe` {
		t.Fatalf("lnk target %q", got)
	}
	// moved EXE detection: different target parses differently
	moved := buildLNK(`D:\Apps\hex-dictate.exe`, "--tray", `D:\Apps`,
		`D:\Apps\hex-dictate.exe`, "Hex Dictate")
	if got := lnkTarget(moved); got != `D:\Apps\hex-dictate.exe` {
		t.Fatalf("moved lnk target %q", got)
	}
	if lnkTarget([]byte("junk")) != "" {
		t.Fatalf("junk should not parse")
	}
}
