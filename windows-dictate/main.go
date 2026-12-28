// hex-dictate.exe — LIVE DICTATION for Windows, Bengali + English only.
//
// Boss speaks, the text is typed/pasted wherever the cursor is
// (browser, Notepad, anywhere):
//
//	F9  = Bengali dictation on/off  (বাংলা)
//	F10 = English dictation on/off
//
// Press the key, speak, press it again — the words appear at the cursor.
// Backup hotkeys: Ctrl+Alt+B (Bengali), Ctrl+Alt+E (English).
//
// First run downloads the model for a language once
// (Bengali ~850 MB, English ~731 MB) into
// %LOCALAPPDATA%\hex-bn-en\models (shared with hex-bn-en.exe),
// then everything works offline.
//
// Models:
//
//	Bengali: sheikhmufrad/Qwen3-ASR-0.6B-Bengali-GGUF (Apache-2.0)
//	English: handy-computer/parakeet-unified-en-0.6b-gguf (Apache-2.0)
//
// Engine:  handy-computer/transcribe.cpp (MIT), embedded in this exe.
package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type model struct {
	name, file, url, sha string
	sizeMB               int
	lang                 string
}

var models = map[string]model{
	"bn": {
		name: "Bengali (বাংলা)", file: "Qwen3-ASR-0.6B-Bengali-Q8_0.gguf",
		url:    "https://huggingface.co/sheikhmufrad/Qwen3-ASR-0.6B-Bengali-GGUF/resolve/main/Qwen3-ASR-0.6B-Bengali-Q8_0.gguf",
		sha:    "908175e58af8184eae84c7da45b878d28fff2a370491dfd53c02b81c79cb42b6",
		sizeMB: 850, lang: "bn",
	},
	"en": {
		name: "English", file: "parakeet-unified-en-0.6b-Q8_0.gguf",
		url:    "https://huggingface.co/handy-computer/parakeet-unified-en-0.6b-gguf/resolve/main/parakeet-unified-en-0.6b-Q8_0.gguf",
		sizeMB: 731, lang: "en",
	},
}

func appDir() string {
	if d := os.Getenv("HEX_MODEL_DIR"); d != "" { // tests / portable use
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

func download(m model, dst string) error {
	fmt.Printf("\nFirst run: downloading the %s model (~%d MB). One time only, please wait...\n", m.name, m.sizeMB)
	fmt.Printf("প্রথমবার %s model download হচ্ছে (~%d MB), একটু অপেক্ষা করুন...\n\n", m.name, m.sizeMB)
	resp, err := http.Get(m.url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("download failed: %s", resp.Status)
	}
	tmp := dst + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	h := sha256.New()
	buf := make([]byte, 1<<20)
	var done int64
	start := time.Now()
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			f.Write(buf[:n])
			h.Write(buf[:n])
			done += int64(n)
			if resp.ContentLength > 0 {
				pct := float64(done) * 100 / float64(resp.ContentLength)
				mbps := float64(done) / 1e6 / time.Since(start).Seconds()
				fmt.Printf("\r  %5.1f%%  %.0f / %.0f MB  (%.1f MB/s)   ", pct,
					float64(done)/1e6, float64(resp.ContentLength)/1e6, mbps)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			return rerr
		}
	}
	f.Close()
	fmt.Println()
	if m.sha != "" {
		if got := hex.EncodeToString(h.Sum(nil)); got != m.sha {
			os.Remove(tmp)
			return fmt.Errorf("checksum mismatch, download corrupted - try again")
		}
		fmt.Println("Checksum OK ✓")
	}
	return os.Rename(tmp, dst)
}

func ensureModel(dir string, m model) (string, error) {
	p := filepath.Join(dir, "models", m.file)
	if st, err := os.Stat(p); err == nil && st.Size() > 100<<20 {
		return p, nil
	}
	return p, download(m, p)
}

// writeFloatWAV writes 16 kHz mono float32 WAV (engine input format)
// from 16-bit PCM samples recorded from the microphone.
func writeFloatWAV(path string, pcm16 []byte) error {
	n := len(pcm16) / 2
	out := make([]float32, n)
	for i := 0; i < n; i++ {
		out[i] = float32(int16(binary.LittleEndian.Uint16(pcm16[i*2:]))) / 32768
	}
	return writeFloatWAVSamples(path, out)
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

// convertWAVTo16k converts any WAV file to 16 kHz mono float32 WAV.
// Used by --test mode (same conversion the v1 file app uses).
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

// transcribe runs the embedded engine on a 16 kHz float WAV and
// returns the transcript text.
func transcribe(engine, modelPath string, m model, wav string) (string, error) {
	args := []string{"-m", modelPath, "-q"}
	if m.lang == "en" { // Bengali model is Bengali-only; forced bn is rejected
		args = append(args, "-l", "en")
	}
	args = append(args, wav)
	cmd := exec.Command(engine, args...)
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("%s", strings.TrimSpace(string(ee.Stderr)))
		}
		return "", err
	}
	for _, l := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(l, "text: ") {
			return strings.TrimSpace(strings.TrimPrefix(l, "text: ")), nil
		}
	}
	return "", fmt.Errorf("no transcript produced (speak a bit louder/longer?)")
}

func enginePath(dir string) (string, error) {
	if e := os.Getenv("HEX_ENGINE"); e != "" {
		return e, nil
	}
	return ensureEngine(dir)
}

func main() {
	// --test <file.wav> <bn|en> : transcribe a file, print result.
	// (Verification mode; normal use is the hotkey dictation below.)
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
		fmt.Printf("RESULT (%s, %.1fs): %s\n", lang, time.Since(start).Seconds(), text)
		return
	}

	if runtime.GOOS != "windows" {
		fmt.Println("hex-dictate is a Windows app. On this OS use: --test <file.wav> <bn|en>")
		return
	}
	runDictation()
}
