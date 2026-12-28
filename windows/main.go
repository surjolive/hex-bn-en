// hex-bn-en.exe — Bengali + English speech-to-text for Windows.
//
// Double-click it, or drag an audio file onto it. On first run it downloads
// the model for the language you pick (Bengali ~850 MB, English ~731 MB)
// into %LOCALAPPDATA%\hex-bn-en\models and reuses it after that.
// The transcription engine (transcribe.cpp, by handy-computer) is embedded
// in this exe and extracted next to the models on first run.
//
// Models:
//   Bengali: sheikhmufrad/Qwen3-ASR-0.6B-Bengali-GGUF (Apache-2.0)
//   English: handy-computer/parakeet-unified-en-0.6b-gguf (Apache-2.0)
// Engine:  handy-computer/transcribe.cpp (MIT)
package main

import (
	"bufio"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

//go:embed engine/transcribe-cli.exe
var engineExe []byte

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
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserHomeDir()
	}
	dir := filepath.Join(base, "hex-bn-en")
	os.MkdirAll(filepath.Join(dir, "models"), 0o755)
	return dir
}

func ensureEngine(dir string) (string, error) {
	p := filepath.Join(dir, "transcribe-cli.exe")
	if st, err := os.Stat(p); err == nil && st.Size() == int64(len(engineExe)) {
		return p, nil
	}
	return p, os.WriteFile(p, engineExe, 0o755)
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
			return fmt.Errorf("checksum mismatch, download corrupted - run again")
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

// --- WAV -> 16 kHz mono float32 WAV (engine input format) ---

func convertWAV(src, dst string) error {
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
	// linear resample to 16 kHz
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
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	dataSize := outN * 4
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

func toWAV16k(src, dir string) (string, error) {
	dst := filepath.Join(dir, "input-16k.wav")
	if strings.EqualFold(filepath.Ext(src), ".wav") {
		if err := convertWAV(src, dst); err == nil {
			return dst, nil
		}
	}
	// other formats: ffmpeg if available
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", fmt.Errorf("only WAV files work without ffmpeg. Install ffmpeg, or convert %s to WAV first", filepath.Base(src))
	}
	cmd := exec.Command(ff, "-y", "-i", src, "-ar", "16000", "-ac", "1", "-c:a", "pcm_f32le", dst)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("ffmpeg failed: %s", strings.TrimSpace(string(out)))
	}
	return dst, nil
}

func pickFile() string {
	// Windows file-open dialog via PowerShell
	ps := `Add-Type -AssemblyName System.Windows.Forms; $d=New-Object System.Windows.Forms.OpenFileDialog; $d.Filter='Audio files|*.wav;*.mp3;*.m4a;*.ogg;*.flac|All files|*.*'; $d.Title='Choose audio file / অডিও ফাইল বাছাই করুন'; if($d.ShowDialog() -eq 'OK'){$d.FileName}`
	out, err := exec.Command("powershell", "-NoProfile", "-Command", ps).Output()
	if err == nil {
		return strings.TrimSpace(string(out))
	}
	return ""
}

func main() {
	reader := bufio.NewReader(os.Stdin)
	fmt.Println("==============================================")
	fmt.Println("  Hex BN+EN — Bengali + English Speech to Text")
	fmt.Println("  বাংলা + English কথা থেকে লেখা")
	fmt.Println("==============================================")

	audio := ""
	if len(os.Args) > 1 {
		audio = os.Args[1]
	}
	for audio == "" {
		fmt.Println("\nChoose an audio file in the window that opens...")
		fmt.Println("(or close it and paste a file path here)")
		audio = pickFile()
		if audio == "" {
			fmt.Print("Audio file path: ")
			line, _ := reader.ReadString('\n')
			audio = strings.Trim(strings.TrimSpace(line), `"`)
		}
	}
	if _, err := os.Stat(audio); err != nil {
		fmt.Println("File not found:", audio)
		pause(reader)
		return
	}

	fmt.Println("\nLanguage / ভাষা:")
	fmt.Println("  1 = Bengali (বাংলা)")
	fmt.Println("  2 = English")
	fmt.Print("Choose 1 or 2: ")
	choice, _ := reader.ReadString('\n')
	m := models["bn"]
	if strings.TrimSpace(choice) == "2" {
		m = models["en"]
	}

	dir := appDir()
	engine, err := ensureEngine(dir)
	if err != nil {
		fail(reader, err)
		return
	}
	modelPath, err := ensureModel(dir, m)
	if err != nil {
		fail(reader, err)
		return
	}
	wav, err := toWAV16k(audio, dir)
	if err != nil {
		fail(reader, err)
		return
	}

	fmt.Printf("\nTranscribing %s in %s... / লেখা হচ্ছে, অপেক্ষা করুন...\n", filepath.Base(audio), m.name)
	start := time.Now()
	args := []string{"-m", modelPath, "-q"}
	if m.lang == "en" { // Bengali model is Bengali-only; forced bn is rejected
		args = append(args, "-l", "en")
	}
	args = append(args, wav)
	cmd := exec.Command(engine, args...)
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			fail(reader, fmt.Errorf("%s", strings.TrimSpace(string(ee.Stderr))))
		} else {
			fail(reader, err)
		}
		return
	}
	// engine prints diagnostics plus a "text: <transcript>" line
	text := ""
	for _, l := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(l, "text: ") {
			text = strings.TrimSpace(strings.TrimPrefix(l, "text: "))
		}
	}
	if text == "" {
		fail(reader, fmt.Errorf("no transcript produced"))
		return
	}

	fmt.Printf("\n---------- Result / ফলাফল (%.0fs) ----------\n%s\n------------------------------------------\n",
		time.Since(start).Seconds(), text)

	outTxt := strings.TrimSuffix(audio, filepath.Ext(audio)) + ".txt"
	if err := os.WriteFile(outTxt, []byte(text+"\n"), 0o644); err == nil {
		fmt.Println("Saved to:", outTxt)
	}
	// copy to clipboard
	clip := exec.Command("powershell", "-NoProfile", "-Command", "Set-Clipboard -Value $input")
	if stdin, err := clip.StdinPipe(); err == nil {
		clip.Start()
		io.WriteString(stdin, text)
		stdin.Close()
		clip.Wait()
		fmt.Println("Copied to clipboard ✓ / কপি হয়ে গেছে, paste করতে পারবেন")
	}
	pause(reader)
}

func fail(r *bufio.Reader, err error) {
	fmt.Println("\nError:", err)
	pause(r)
}

func pause(r *bufio.Reader) {
	fmt.Print("\nPress Enter to close / বন্ধ করতে Enter চাপুন...")
	r.ReadString('\n')
	_ = strconv.Itoa // keep strconv linked for future options
}
