// hex-dictate.exe — LIVE DICTATION for Windows, Bengali + English only.
//
// Boss speaks, the text is typed/pasted wherever the cursor is
// (browser, Notepad, anywhere). Two ways to talk, BOTH work:
//
//	HOLD  F9, speak Bengali, RELEASE F9  -> text appears at cursor
//	TAP   F9, speak Bengali, TAP F9 again -> text appears at cursor
//	HOLD/TAP F10 = English. Backup: Ctrl+Alt+B / Ctrl+Alt+E.
//
// A small always-visible status window shows exactly what is happening
// (model download %, recording + mic level, writing, done, errors) in
// Bengali + English, so it never looks like "nothing happens".
//
// First run downloads the Bengali model once (~850 MB, visible
// progress, resumable); English (~731 MB) downloads on first F10 use.
// Models live in %LOCALAPPDATA%\hex-bn-en\models (shared with
// hex-bn-en.exe), then everything works offline.
//
// Models:
//
//	Bengali: sheikhmufrad/Qwen3-ASR-0.6B-Bengali-GGUF (Apache-2.0)
//	English: handy-computer/parakeet-unified-en-0.6b-gguf (Apache-2.0)
//
// Engine: handy-computer/transcribe.cpp (MIT), embedded in this exe.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type model struct {
	name, file, url, sha string
	sizeBytes            int64
	lang                 string
}

var models = map[string]model{
	"bn": {
		name: "বাংলা (Bengali)", file: "Qwen3-ASR-0.6B-Bengali-Q8_0.gguf",
		url:       "https://huggingface.co/sheikhmufrad/Qwen3-ASR-0.6B-Bengali-GGUF/resolve/main/Qwen3-ASR-0.6B-Bengali-Q8_0.gguf",
		sha:       "908175e58af8184eae84c7da45b878d28fff2a370491dfd53c02b81c79cb42b6",
		sizeBytes: 850423584, lang: "bn",
	},
	"en": {
		name: "English", file: "parakeet-unified-en-0.6b-Q8_0.gguf",
		url:       "https://huggingface.co/handy-computer/parakeet-unified-en-0.6b-gguf/resolve/main/parakeet-unified-en-0.6b-Q8_0.gguf",
		sha:       "4b50b6dd862bf6e346929aaf4f5eaacec003bfa3f56462d6c874b41ef2f38795",
		sizeBytes: 731357568, lang: "en",
	},
}

func (m model) sizeMB() int64 { return m.sizeBytes / 1000000 }

// ---------- status + log (visible window on Windows, console always) --

// statusFn is set by the Windows layer to update the status window.
// title = big line, detail = second line.
var statusFn func(title, detail string)
var levelFn func(rms float64)
var progressFn func(pct float64) // -1 hides the bar
var transcriptFn func(text string)

func setProgress(pct float64) {
	if progressFn != nil {
		progressFn(pct)
	}
}

func setTranscript(text string) {
	if transcriptFn != nil {
		transcriptFn(text)
	}
}

func setStatus(title, detail string) {
	fmt.Println("»", title, "|", detail)
	logLine("STATUS %s | %s", title, detail)
	if statusFn != nil {
		statusFn(title, detail)
	}
}

func setLevel(rms float64) {
	if levelFn != nil {
		levelFn(rms)
	}
}

var (
	logMu    sync.Mutex
	logFiles []*os.File
)

// initLog opens BOTH log locations (next to the EXE and in
// %LOCALAPPDATA%\hex-bn-en) so a log exists wherever Boss looks,
// even if one folder is not writable (e.g. Program Files).
func initLog() string {
	paths := []string{}
	if exe, err := os.Executable(); err == nil {
		paths = append(paths, filepath.Join(filepath.Dir(exe), "hex-dictate.log"))
	}
	paths = append(paths, filepath.Join(appDir(), "hex-dictate.log"))
	seen := map[string]bool{}
	first := ""
	for _, p := range paths {
		if seen[p] {
			continue
		}
		seen[p] = true
		if f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			logFiles = append(logFiles, f)
			if first == "" {
				first = p
			}
		}
	}
	logLine("=== hex-dictate started %s logs=%v ===", time.Now().Format("2006-01-02 15:04:05"), paths)
	return first
}

// closeLogFiles releases log handles so uninstall can delete them.
func closeLogFiles() {
	logMu.Lock()
	defer logMu.Unlock()
	for _, f := range logFiles {
		f.Close()
	}
	logFiles = nil
}

func logLine(format string, args ...any) {
	logMu.Lock()
	defer logMu.Unlock()
	line := time.Now().Format("15:04:05.000") + " " + fmt.Sprintf(format, args...) + "\n"
	// No f.Sync() per line: fsync on a slow/antivirus-scanned disk
	// can stall for seconds, and logLine is called from the UI
	// thread too — that stall looked like "Not Responding".
	for _, f := range logFiles {
		f.WriteString(line)
	}
}

// ---------- cancel registry (Cancel button / watchdog) ----------
//
// Exactly one heavy job (download / model verify / transcription /
// self-test) runs at a time; its context cancel func is registered
// here so the window's Cancel button can always stop it and the app
// recovers to Ready instead of hanging in "busy" forever.

var (
	cancelMu     sync.Mutex
	cancelFn     context.CancelFunc
	cancelWhat   string
	busySince    atomic.Int64 // unix nano, 0 = not busy
	heartbeatSeq atomic.Int64
)

func registerCancel(what string) context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancelMu.Lock()
	cancelFn, cancelWhat = cancel, what
	cancelMu.Unlock()
	busySince.Store(time.Now().UnixNano())
	logLine("BUSY start %s", what)
	return ctx
}

func clearCancel() {
	cancelMu.Lock()
	cancelFn, cancelWhat = nil, ""
	cancelMu.Unlock()
	busySince.Store(0)
	logLine("BUSY done")
}

// cancelBusy stops the current heavy job. Returns what was cancelled.
func cancelBusy() string {
	cancelMu.Lock()
	fn, what := cancelFn, cancelWhat
	cancelMu.Unlock()
	if fn != nil {
		logLine("CANCEL requested: %s", what)
		fn()
		return what
	}
	return ""
}

func busyElapsed() time.Duration {
	if t := busySince.Load(); t != 0 {
		return time.Since(time.Unix(0, t))
	}
	return 0
}

// ---------- hold-to-talk AND tap-to-toggle decision logic ----------
//
// Boss held F9 while speaking and nothing happened with the old
// toggle-only build. Both styles must work:
//   - HOLD key, speak, RELEASE -> stop & write (push-to-talk)
//   - TAP key, speak, TAP again -> stop & write (toggle)

type keyAction int

const (
	actNone keyAction = iota
	actStart
	actStop
	actKeepRecording // quick tap released: toggle mode, keep recording
	actBusy
)

const holdThresholdMs = 450

// decideKey is the pure state machine (unit-tested).
// recording: currently recording; startedByThisPress: this very press
// started the recording and the key is still down; busy: transcribing
// or downloading; down: key-down event (false = key-up);
// heldMs: how long the key was held (key-up only).
func decideKey(recording, startedByThisPress, busy, down bool, heldMs int64) keyAction {
	if busy {
		return actBusy
	}
	if down {
		if recording && !startedByThisPress {
			return actStop // second tap stops toggle recording
		}
		if recording {
			return actNone // auto-repeat while held
		}
		return actStart
	}
	// key up
	if recording && startedByThisPress {
		if heldMs >= holdThresholdMs {
			return actStop // push-to-talk release
		}
		return actKeepRecording // quick tap: toggle on
	}
	return actNone
}

// ---------- audio helpers ----------

// rmsLevel returns 0..1 RMS of 16-bit PCM.
func rmsLevel(pcm []byte) float64 {
	n := len(pcm) / 2
	if n == 0 {
		return 0
	}
	var sum float64
	for i := 0; i < n; i++ {
		v := float64(int16(binary.LittleEndian.Uint16(pcm[i*2:]))) / 32768
		sum += v * v
	}
	return math.Sqrt(sum / float64(n))
}

// pcm16To16kMono converts 16-bit PCM (any rate/channels) to
// 16 kHz mono float32 samples for the engine.
func pcm16To16kMono(pcm []byte, rate, channels int) []float32 {
	if channels < 1 {
		channels = 1
	}
	frames := len(pcm) / (2 * channels)
	mono := make([]float32, frames)
	for i := 0; i < frames; i++ {
		var sum float32
		for c := 0; c < channels; c++ {
			o := (i*channels + c) * 2
			sum += float32(int16(binary.LittleEndian.Uint16(pcm[o:]))) / 32768
		}
		mono[i] = sum / float32(channels)
	}
	if rate == 16000 {
		return mono
	}
	outN := int(float64(frames) * 16000 / float64(rate))
	out := make([]float32, outN)
	for i := 0; i < outN; i++ {
		pos := float64(i) * float64(rate) / 16000
		j := int(pos)
		frac := float32(pos - float64(j))
		if j+1 < frames {
			out[i] = mono[j]*(1-frac) + mono[j+1]*frac
		} else if j < frames {
			out[i] = mono[j]
		}
	}
	return out
}

func writeFloatWAVSamples(path string, out []float32) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	dataSize := len(out) * 4
	hdr := make([]byte, 44)
	copy(hdr, "RIFF")
	binary.LittleEndian.PutUint32(hdr[4:], uint32(36+dataSize))
	copy(hdr[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(hdr[16:], 16)
	binary.LittleEndian.PutUint16(hdr[20:], 3) // float
	binary.LittleEndian.PutUint16(hdr[22:], 1)
	binary.LittleEndian.PutUint32(hdr[24:], 16000)
	binary.LittleEndian.PutUint32(hdr[28:], 64000)
	binary.LittleEndian.PutUint16(hdr[32:], 4)
	binary.LittleEndian.PutUint16(hdr[34:], 32)
	copy(hdr[36:], "data")
	binary.LittleEndian.PutUint32(hdr[40:], uint32(dataSize))
	f.Write(hdr)
	return binary.Write(f, binary.LittleEndian, out)
}

// convertWAVTo16k converts any WAV file to 16 kHz mono float32 WAV
// (--test mode; same conversion as the v1 file app).
func convertWAVTo16k(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if len(data) < 44 || string(data[0:4]) != "RIFF" {
		return fmt.Errorf("not a WAV file")
	}
	var channels, rate, bits, format int
	var pcm []byte
	for off := 12; off+8 <= len(data); {
		id := string(data[off : off+4])
		sz := int(binary.LittleEndian.Uint32(data[off+4:]))
		body := data[off+8:]
		if sz > len(body) {
			sz = len(body)
		}
		switch id {
		case "fmt ":
			format = int(binary.LittleEndian.Uint16(body))
			channels = int(binary.LittleEndian.Uint16(body[2:]))
			rate = int(binary.LittleEndian.Uint32(body[4:]))
			bits = int(binary.LittleEndian.Uint16(body[14:]))
		case "data":
			pcm = body[:sz]
		}
		off += 8 + sz + sz%2
	}
	if pcm == nil || channels == 0 || rate == 0 {
		return fmt.Errorf("bad WAV file")
	}
	bytesPer := bits / 8
	frames := len(pcm) / (bytesPer * channels)
	mono := make([]float32, frames)
	for i := 0; i < frames; i++ {
		var sum float32
		for c := 0; c < channels; c++ {
			o := (i*channels + c) * bytesPer
			switch {
			case format == 3 && bits == 32:
				sum += math.Float32frombits(binary.LittleEndian.Uint32(pcm[o:]))
			case bits == 16:
				sum += float32(int16(binary.LittleEndian.Uint16(pcm[o:]))) / 32768
			case bits == 24:
				v := int32(pcm[o]) | int32(pcm[o+1])<<8 | int32(pcm[o+2])<<16
				if v&0x800000 != 0 {
					v |= ^0xffffff
				}
				sum += float32(v) / 8388608
			case bits == 32:
				sum += float32(int32(binary.LittleEndian.Uint32(pcm[o:]))) / 2147483648
			case bits == 8:
				sum += (float32(pcm[o]) - 128) / 128
			}
		}
		mono[i] = sum / float32(channels)
	}
	outN := int(float64(frames) * 16000 / float64(rate))
	out := make([]float32, outN)
	for i := 0; i < outN; i++ {
		pos := float64(i) * float64(rate) / 16000
		j := int(pos)
		frac := float32(pos - float64(j))
		if j+1 < frames {
			out[i] = mono[j]*(1-frac) + mono[j+1]*frac
		} else if j < frames {
			out[i] = mono[j]
		}
	}
	return writeFloatWAVSamples(dst, out)
}

// ---------- model download (visible progress, resumable) ----------

func appDir() string {
	if d := os.Getenv("HEX_MODEL_DIR"); d != "" {
		os.MkdirAll(filepath.Join(d, "models"), 0o755)
		return d
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserHomeDir()
	}
	dir := filepath.Join(base, "hex-bn-en")
	os.MkdirAll(filepath.Join(dir, "models"), 0o755)
	return dir
}

// modelPresent: exact size AND GGUF magic header. A partial or
// corrupt file (interrupted download, disk error) counts as NOT
// available, so the window shows Download again instead of the
// engine hanging/crashing on a bad model.
func modelPresent(dir string, m model) (string, bool) {
	p := filepath.Join(dir, "models", m.file)
	st, err := os.Stat(p)
	if err != nil {
		return p, false
	}
	if m.sizeBytes > 0 && st.Size() != m.sizeBytes {
		return p, false
	}
	if st.Size() < 100<<20 {
		return p, false
	}
	f, err := os.Open(p)
	if err != nil {
		return p, false
	}
	defer f.Close()
	magic := make([]byte, 4)
	if _, err := f.ReadAt(magic, 0); err != nil || string(magic) != "GGUF" {
		logLine("MODEL bad magic %s %q", p, magic)
		return p, false
	}
	return p, true
}

// verifyModelSHA full checksum in a worker goroutine with visible
// progress; cancellable. Used by the self-test.
func verifyModelSHA(ctx context.Context, path string, m model) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, _ := f.Stat()
	total := st.Size()
	h := sha256.New()
	buf := make([]byte, 4<<20)
	var done int64
	last := time.Time{}
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("বাতিল করা হইছে")
		default:
		}
		n, rerr := f.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
			done += int64(n)
			if time.Since(last) > 500*time.Millisecond {
				last = time.Now()
				pct := float64(done) * 100 / float64(total)
				setProgress(pct)
				setStatus(fmt.Sprintf("Model যাচাই হচ্ছে… %s  %.0f%%", m.name, pct),
					"Checksum মিলাইতেছি — window আটকাবে না, চাইলে Cancel চাপো।")
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	setProgress(-1)
	if m.sha != "" && hex.EncodeToString(h.Sum(nil)) != m.sha {
		return fmt.Errorf("checksum মিলে নাই — model নষ্ট, আবার download লাগবে")
	}
	logLine("MODEL sha OK %s", m.lang)
	return nil
}

func netDialer() *net.Dialer { return &net.Dialer{Timeout: 15 * time.Second} }

var downloadStallTimeout = 30 * time.Second

func download(m model, dst string) error {
	return downloadCtx(context.Background(), m, dst)
}

func downloadCtx(ctx context.Context, m model, dst string) error {
	tmp := dst + ".part"
	var have int64
	if st, err := os.Stat(tmp); err == nil {
		have = st.Size()
	}
	if have >= m.sizeBytes && m.sizeBytes > 0 {
		have = 0
		os.Remove(tmp)
	}
	setStatus(fmt.Sprintf("Model download হচ্ছে… %s", m.name),
		fmt.Sprintf("প্রথমবার একবারই হবে (~%d MB)। শেষ না হওয়া পর্যন্ত অপেক্ষা করো।", m.sizeMB()))
	logLine("DOWNLOAD start %s have=%d url=%s", m.lang, have, m.url)

	req, _ := http.NewRequestWithContext(ctx, "GET", m.url, nil)
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
	}
	client := &http.Client{Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           netDialer().DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	}}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("internet পাওয়া যাচ্ছে না: %v", err)
	}
	defer resp.Body.Close()
	if have > 0 && resp.StatusCode == 200 {
		have = 0 // server ignored Range: restart
	} else if resp.StatusCode != 200 && resp.StatusCode != 206 {
		return fmt.Errorf("download failed: %s", resp.Status)
	}
	total := m.sizeBytes
	if resp.ContentLength > 0 {
		total = have + resp.ContentLength
	}
	flags := os.O_CREATE | os.O_WRONLY
	if have > 0 {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(tmp, flags, 0o644)
	if err != nil {
		return err
	}
	h := sha256.New()
	if have > 0 { // hash the resumed part too (worker thread, visible)
		setStatus("আগের download যাচাই হচ্ছে…", fmt.Sprintf("%d MB আগেই নামছে, checksum মিলাইতেছি।", have/1000000))
		old, err := os.Open(tmp)
		if err == nil {
			io.Copy(h, old)
			old.Close()
		}
	}
	buf := make([]byte, 1<<20)
	done := have
	start := time.Now()
	lastReport := time.Time{}
	// Stall watchdog: a dead connection must not hang the app in
	// "busy" forever (Boss: model download-এর পর Not Responding).
	var lastByte atomic.Int64
	lastByte.Store(time.Now().UnixNano())
	stallCtx, stallCancel := context.WithCancel(ctx)
	defer stallCancel()
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-stallCtx.Done():
				return
			case <-t.C:
				if time.Since(time.Unix(0, lastByte.Load())) > downloadStallTimeout {
					logLine("DOWNLOAD stall >%s, aborting", downloadStallTimeout)
					resp.Body.Close()
					return
				}
			}
		}
	}()
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			lastByte.Store(time.Now().UnixNano())
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return werr
			}
			h.Write(buf[:n])
			done += int64(n)
			if time.Since(lastReport) > 500*time.Millisecond {
				lastReport = time.Now()
				pct := float64(done) * 100 / float64(total)
				mbps := float64(done-have) / 1e6 / math.Max(0.1, time.Since(start).Seconds())
				setProgress(pct)
				setStatus(fmt.Sprintf("Model download হচ্ছে… %s  %.0f%%", m.name, pct),
					fmt.Sprintf("%d / %d MB  (%.1f MB/s) — একবারই হবে, অপেক্ষা করো", done/1000000, total/1000000, mbps))
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			if ctx.Err() != nil {
				return fmt.Errorf("বাতিল করা হইছে (%d MB হইছিল, আবার download দিলে ওখান থেকেই শুরু হবে)", done/1000000)
			}
			return fmt.Errorf("download মাঝপথে থামলো (%d MB হইছিল) — আবার চালালে ওখান থেকেই শুরু হবে: %v", done/1000000, rerr)
		}
	}
	f.Close()
	if m.sha != "" {
		if got := hex.EncodeToString(h.Sum(nil)); got != m.sha {
			os.Remove(tmp)
			return fmt.Errorf("download নষ্ট হইছে (checksum মিলে নাই) — আবার চেষ্টা করো")
		}
		logLine("DOWNLOAD checksum OK %s", m.lang)
	}
	if err := os.Rename(tmp, dst); err != nil {
		return err
	}
	setProgress(-1)
	setStatus(fmt.Sprintf("%s model ready", m.name), "এখন বললেই লেখা হবে।")
	return nil
}

func ensureModel(dir string, m model) (string, error) {
	return ensureModelCtx(context.Background(), dir, m)
}

func ensureModelCtx(ctx context.Context, dir string, m model) (string, error) {
	p, ok := modelPresent(dir, m)
	if ok {
		return p, nil
	}
	if st, err := os.Stat(p); err == nil && st.Size() > 0 {
		// Corrupt/partial model file: move aside so Download is clean
		// and the engine never sees it.
		bad := fmt.Sprintf("%s.bad-%d", p, time.Now().Unix())
		logLine("MODEL corrupt size=%d want=%d, moving to %s", st.Size(), m.sizeBytes, bad)
		os.Rename(p, bad)
		setStatus("Model নষ্ট ছিল, আবার download হবে", m.name+" — আগের নষ্ট file সরাইয়া রাখছি।")
	}
	return p, downloadCtx(ctx, m, p)
}

// ---------- transcription ----------

// transcribe runs the embedded engine. Empty text (nothing heard) is
// returned as ("", nil) so the caller can show a clear message
// instead of silently pasting nothing.
func transcribe(engine, modelPath string, m model, wav string) (string, error) {
	return transcribeCtx(context.Background(), engine, modelPath, m, wav, 10*time.Minute, nil)
}

// transcribeCtx runs the engine as a child process with a hard
// timeout and cancellation. The old build used cmd.Output() with NO
// timeout: if the engine hung (slow CPU model load, bad model,
// unsupported CPU instructions), busy stayed true forever and every
// F9 press did nothing — Boss's "Not Responding / voice does
// nothing". Now: elapsed timer ticks, Cancel kills the engine, and
// a hang becomes a clear Bengali error + back to Ready.
func transcribeCtx(ctx context.Context, engine, modelPath string, m model, wav string,
	timeout time.Duration, tick func(elapsed time.Duration)) (string, error) {
	args := []string{"-m", modelPath, "-q"}
	if m.lang == "en" { // Bengali model is Bengali-only; forced bn rejected
		args = append(args, "-l", "en")
	}
	args = append(args, wav)
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, engine, args...)
	hideWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// If the engine is killed but a child/pipe lingers, Wait must
	// still return promptly — otherwise timeout/cancel don't work.
	cmd.WaitDelay = 2 * time.Second
	start := time.Now()
	logLine("ENGINE start %s model=%s wav=%s timeout=%s", engine, modelPath, wav, timeout)
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("engine চালু হইলো না: %v", err)
	}
	logLine("ENGINE pid=%d", cmd.Process.Pid)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	var err error
loop:
	for {
		select {
		case err = <-done:
			break loop
		case <-ticker.C:
			if tick != nil {
				tick(time.Since(start))
			}
			logLine("ENGINE running %.0fs", time.Since(start).Seconds())
		}
	}
	elapsed := time.Since(start)
	if ctx.Err() != nil {
		logLine("ENGINE cancelled after %s", elapsed)
		return "", fmt.Errorf("বাতিল করা হইছে")
	}
	if runCtx.Err() == context.DeadlineExceeded {
		logLine("ENGINE TIMEOUT after %s stderr=%q", elapsed, tailStr(stderr.String(), 500))
		return "", fmt.Errorf("লেখা বানাইতে বেশি সময় লাগতেছে (%s) — থামাইয়া দিলাম। ছোট করে আবার বলো, অথবা Test করো button-এ দেখো কোথায় আটকায়।", elapsed.Round(time.Second))
	}
	if err != nil {
		logLine("ENGINE exit err=%v after %s stderr=%q", err, elapsed, tailStr(stderr.String(), 500))
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("%s", tailStr(msg, 300))
	}
	logLine("ENGINE done %.1fs", elapsed.Seconds())
	for _, l := range strings.Split(stdout.String(), "\n") {
		if strings.HasPrefix(l, "text: ") {
			return strings.TrimSpace(strings.TrimPrefix(l, "text: ")), nil
		}
	}
	return "", nil // engine heard nothing usable
}

func tailStr(s string, n int) string {
	if len(s) > n {
		return "…" + s[len(s)-n:]
	}
	return s
}

// engineProbe checks the engine binary actually runs on this CPU
// (no args = prints usage and exits). A hang or illegal-instruction
// crash is reported instead of freezing dictation later.
func engineProbe(ctx context.Context, engine string) error {
	runCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, engine)
	hideWindow(cmd)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if runCtx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("engine চালু হইয়া আটকাইয়া গেছে (15 সেকেন্ডে সাড়া নাই)")
	}
	if ctx.Err() != nil {
		return fmt.Errorf("বাতিল করা হইছে")
	}
	// usage error exit is expected and proves it runs
	logLine("ENGINE probe ok err=%v out=%.80q", err, out.String())
	if err != nil && !strings.Contains(out.String(), "usage:") {
		return fmt.Errorf("engine চলতেছে না: %v", err)
	}
	return nil
}

func enginePath(dir string) (string, error) {
	if e := os.Getenv("HEX_ENGINE"); e != "" {
		return e, nil
	}
	return ensureEngine(dir)
}

func main() {
	logPath := initLog()
	_ = logPath

	// --test <file.wav> <bn|en> : transcribe a file through the exact
	// same pipeline. Prints RESULT, or EMPTY if nothing was heard.
	if len(os.Args) >= 4 && os.Args[1] == "--test" {
		lang := os.Args[3]
		m, ok := models[lang]
		if !ok {
			fmt.Println("language must be bn or en")
			os.Exit(2)
		}
		dir := appDir()
		engine, err := enginePath(dir)
		if err != nil {
			fmt.Println("Error:", err)
			os.Exit(1)
		}
		modelPath, err := ensureModel(dir, m)
		if err != nil {
			fmt.Println("Error:", err)
			os.Exit(1)
		}
		wav := filepath.Join(dir, "dictate-test-16k.wav")
		if err := convertWAVTo16k(os.Args[2], wav); err != nil {
			fmt.Println("Error:", err)
			os.Exit(1)
		}
		start := time.Now()
		text, err := transcribe(engine, modelPath, m, wav)
		if err != nil {
			fmt.Println("Error:", err)
			os.Exit(1)
		}
		res := ""
		if text == "" {
			res = fmt.Sprintf("EMPTY (%s, %.1fs): কিছু শোনা যায় নাই, আবার বলো", lang, time.Since(start).Seconds())
		} else {
			res = fmt.Sprintf("RESULT (%s, %.1fs): %s", lang, time.Since(start).Seconds(), text)
		}
		fmt.Println(res)
		logLine("%s", res)
		os.WriteFile(filepath.Join(dir, "hex-dictate-test.txt"), []byte(res+"\n"), 0o644)
		return
	}

	if runtime.GOOS != "windows" {
		fmt.Println("hex-dictate is a Windows app. On this OS use: --test <file.wav> <bn|en>")
		return
	}
	runDictation()
}
