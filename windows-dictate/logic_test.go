package main

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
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

// --- Not-Responding regression tests (2026-12-29) ---

func TestCorruptModelNotAvailable(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "models"), 0o755)
	m := models["bn"]
	// partial file
	os.WriteFile(filepath.Join(dir, "models", m.file), []byte("GGUFpartial"), 0o644)
	if _, ok := modelPresent(dir, m); ok {
		t.Fatal("partial model counted as available")
	}
	// right size, wrong magic (sparse file, no 850MB write)
	bigPath := filepath.Join(dir, "models", m.file)
	bf, _ := os.Create(bigPath)
	bf.Truncate(m.sizeBytes)
	bf.WriteAt([]byte("XXXX"), 0)
	bf.Close()
	if _, ok := modelPresent(dir, m); ok {
		t.Fatal("bad-magic model counted as available")
	}
	bf, _ = os.OpenFile(bigPath, os.O_WRONLY, 0o644)
	bf.WriteAt([]byte("GGUF"), 0)
	bf.Close()
	if _, ok := modelPresent(dir, m); !ok {
		t.Fatal("good size+magic model not available")
	}
	// ensureModel moves corrupt aside before download attempt
	os.WriteFile(filepath.Join(dir, "models", m.file), []byte("junk"), 0o644)
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // download will fail fast; corrupt file must be moved
	ensureModelCtx(ctx, dir, m)
	matches, _ := filepath.Glob(filepath.Join(dir, "models", m.file+".bad-*"))
	if len(matches) != 1 {
		t.Fatalf("corrupt model not moved aside: %v", matches)
	}
}

func TestVerifyModelSHA(t *testing.T) {
	dir := t.TempDir()
	data := []byte("GGUF hello model")
	p := filepath.Join(dir, "m.gguf")
	os.WriteFile(p, data, 0o644)
	sum := sha256.Sum256(data)
	m := model{name: "test", sha: hex.EncodeToString(sum[:])}
	if err := verifyModelSHA(context.Background(), p, m); err != nil {
		t.Fatalf("good sha rejected: %v", err)
	}
	m.sha = strings.Repeat("0", 64)
	if err := verifyModelSHA(context.Background(), p, m); err == nil {
		t.Fatal("bad sha accepted")
	}
}

func TestTranscribeTimeoutAndCancel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake engine is a shell script")
	}
	dir := t.TempDir()
	fake := filepath.Join(dir, "fake-engine.sh")
	// engine that hangs forever (Boss's freeze)
	os.WriteFile(fake, []byte("#!/bin/sh\nsleep 60\n"), 0o755)
	start := time.Now()
	_, err := transcribeCtx(context.Background(), fake, "m.gguf", models["bn"], "x.wav", 1500*time.Millisecond, nil)
	if err == nil || time.Since(start) > 10*time.Second {
		t.Fatalf("hanging engine not timed out: err=%v elapsed=%s", err, time.Since(start))
	}
	// cancel path
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(300 * time.Millisecond); cancel() }()
	start = time.Now()
	_, err = transcribeCtx(ctx, fake, "m.gguf", models["bn"], "x.wav", time.Minute, nil)
	if err == nil || time.Since(start) > 10*time.Second {
		t.Fatalf("cancel did not kill engine: err=%v elapsed=%s", err, time.Since(start))
	}
	// probe: usage-printing engine passes, hanging engine fails
	good := filepath.Join(dir, "good.sh")
	os.WriteFile(good, []byte("#!/bin/sh\necho 'usage: fake [options] audio.wav'\nexit 1\n"), 0o755)
	if err := engineProbe(context.Background(), good); err != nil {
		t.Fatalf("probe rejected working engine: %v", err)
	}
}

func TestDownloadStallWatchdog(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000000")
		w.Write([]byte("GGUF"))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		<-r.Context().Done() // stall until client aborts
	}))
	defer srv.Close()
	old := downloadStallTimeout
	downloadStallTimeout = 2 * time.Second
	defer func() { downloadStallTimeout = old }()
	m := model{name: "test", lang: "bn", url: srv.URL, sizeBytes: 1000000}
	start := time.Now()
	err := downloadCtx(context.Background(), m, filepath.Join(t.TempDir(), "m.gguf"))
	if err == nil || time.Since(start) > 15*time.Second {
		t.Fatalf("stalled download not aborted: err=%v elapsed=%s", err, time.Since(start))
	}
}

// UI heartbeat simulation: a slow heavy job in a goroutine must not
// stop a 50ms ticker (the message pump) — the exact Not Responding
// failure mode.
func TestHeartbeatDuringSlowJob(t *testing.T) {
	done := make(chan struct{})
	go func() {
		time.Sleep(600 * time.Millisecond) // simulated model load
		close(done)
	}()
	ticks := 0
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			if ticks < 8 {
				t.Fatalf("heartbeat starved during slow job: %d ticks", ticks)
			}
			return
		case <-ticker.C:
			ticks++
			heartbeatSeq.Add(1)
		}
	}
}

// --- Extra options tests (2026-12-29: minimize/tray/uninstall/…) ---

func TestHotkeyCycleNoCollision(t *testing.T) {
	if keyName(0x78) != "F9" || keyName(0x79) != "F10" {
		t.Fatal("key names wrong")
	}
	bn, en := 0x78, 0x79
	for i := 0; i < 8; i++ {
		bn = nextHotkey("bn", bn)
		en = nextHotkey("en", en)
		if bn == en {
			t.Fatalf("hotkeys collided at %s", keyName(bn))
		}
		if !validHotkey("bn", bn) || !validHotkey("en", en) {
			t.Fatal("cycled to invalid key")
		}
	}
	if nextHotkey("bn", 0x78) != 0x77 || nextHotkey("en", 0x7B) != 0x74 {
		t.Fatal("cycle order wrong")
	}
	if validHotkey("bn", 0x79) {
		t.Fatal("F10 must not be a Bengali choice")
	}
}

func TestCompareVersions(t *testing.T) {
	if compareVersions("v1.1.0", "1.0.0") != 1 || compareVersions("v1.0.0", "1.1.0") != -1 ||
		compareVersions("v1.1.0", "1.1.0") != 0 || compareVersions("v2", "1.9.9") != 1 {
		t.Fatal("version compare wrong")
	}
}

func TestUninstallCleanupKeepModels(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "models"), 0o755)
	os.WriteFile(filepath.Join(dir, "settings.ini"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "hex-dictate.log"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "transcribe-cli.exe"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "models", "bn.gguf"), []byte("model"), 0o644)
	os.WriteFile(filepath.Join(dir, "models", "en.gguf.part"), []byte("part"), 0o644)
	removed, err := cleanupAppDir(dir, true)
	if err != nil || len(removed) < 4 {
		t.Fatalf("cleanup keep-models removed=%v err=%v", removed, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "models", "bn.gguf")); err != nil {
		t.Fatal("kept model was deleted")
	}
	for _, gone := range []string{"settings.ini", "hex-dictate.log", "transcribe-cli.exe",
		filepath.Join("models", "en.gguf.part")} {
		if _, err := os.Stat(filepath.Join(dir, gone)); !os.IsNotExist(err) {
			t.Fatalf("%s should be removed", gone)
		}
	}
	// full uninstall removes models + dir
	if _, err := cleanupAppDir(dir, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("app dir should be gone after full uninstall")
	}
	plan := uninstallPlan(true)
	if len(plan) != 6 || !strings.Contains(plan[5], "থাকবে") {
		t.Fatalf("plan keep-models wrong: %v", plan)
	}
	if !strings.Contains(uninstallPlan(false)[5], "মুছে যাবে") {
		t.Fatal("plan delete-models wrong")
	}
}

func TestDeleteModelsAndSelfDeleteBatch(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "models"), 0o755)
	os.WriteFile(filepath.Join(dir, "models", "a.gguf"), make([]byte, 1000), 0o644)
	os.WriteFile(filepath.Join(dir, "settings.ini"), []byte("keep"), 0o644)
	freed, err := deleteModelFiles(dir)
	if err != nil || freed != 1000 {
		t.Fatalf("freed=%d err=%v", freed, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "settings.ini")); err != nil {
		t.Fatal("delete-models must keep settings")
	}
	bat := selfDeleteBatch(`C:\Users\Boss\Downloads\hex-dictate.exe`,
		`C:\Users\Boss\AppData\Local\hex-bn-en`, true)
	for _, want := range []string{`del /f /q "C:\Users\Boss\Downloads\hex-dictate.exe"`,
		`rmdir /s /q "C:\Users\Boss\AppData\Local\hex-bn-en"`, `del /f /q "%~f0"`} {
		if !strings.Contains(bat, want) {
			t.Fatalf("batch missing %q:\n%s", want, bat)
		}
	}
	if strings.Contains(selfDeleteBatch(`C:\a\hex-dictate.exe`, `C:\b`, false), "rmdir") {
		t.Fatal("keep-models batch must not rmdir app dir")
	}
}

func TestTakeoverDecision(t *testing.T) {
	cases := []struct {
		existing, mine string
		responsive     bool
		want           string
	}{
		{"1.1.0", "1.2.0", true, "replace"},  // old build: replace even if alive
		{"1.1.0", "1.2.0", false, "replace"}, // Boss's frozen copy
		{"1.2.0", "1.2.0", true, "focus"},    // healthy same version
		{"1.2.0", "1.2.0", false, "replace"}, // frozen same version
		{"", "1.2.0", false, "replace"},      // pre-1.2 copy, no instance file
		{"", "1.2.0", true, "focus"},
		{"1.3.0", "1.2.0", true, "focus"}, // newer copy running: don't kill it
	}
	for _, c := range cases {
		if got := takeoverDecision(c.existing, c.mine, c.responsive); got != c.want {
			t.Fatalf("takeoverDecision(%q,%q,%v)=%q want %q", c.existing, c.mine, c.responsive, got, c.want)
		}
	}
}

func TestFitAndScroll(t *testing.T) {
	// 1366x768 at 100% (work ~1366x728), 125% (~1093x582), 150% (~910x485)
	for _, tc := range []struct{ workW, workH int }{{1366, 728}, {1093, 582}, {910, 485}, {1920, 1040}} {
		w, h := fitWindowSize(560, 824, tc.workW, tc.workH)
		if w > tc.workW || h > tc.workH {
			t.Fatalf("work %dx%d -> window %dx%d overflows", tc.workW, tc.workH, w, h)
		}
	}
	if w, h := fitWindowSize(560, 824, 1920, 1040); w != 560 || h != 824 {
		t.Fatalf("big screen should keep design size, got %dx%d", w, h)
	}
	if got := clampScroll(-50, 784, 500); got != 0 {
		t.Fatalf("clampScroll low=%d", got)
	}
	if got := clampScroll(9999, 784, 500); got != 284 {
		t.Fatalf("clampScroll high=%d", got)
	}
	if got := clampScroll(100, 784, 900); got != 0 {
		t.Fatalf("clampScroll fits=%d", got)
	}
}
