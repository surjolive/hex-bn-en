# Hex BN+EN — Bengali + English LIVE DICTATION (মুখে বলুন, লেখা হবে)

## 🎙️ hex-dictate.exe — মুখে বলুন, cursor-এর জায়গায় লেখা বসবে

Windows 10/11 (64-bit)-এ **live dictation**: browser, Notepad, যেকোনো
জায়গায় cursor রেখে key চাপুন, কথা বলুন, আবার key চাপুন — লেখা ওখানেই
বসে যাবে। শুধু **বাংলা + English**, পরিষ্কার spelling।

- **F9** = বাংলা বলুন (আবার F9 = শেষ) · **F10** = Speak English (F10 again = done)
- Backup: **Ctrl+Alt+B** = বাংলা · **Ctrl+Alt+E** = English
- Tray icon right-click = menu/Exit; beep শুনলেই বুঝবেন recording শুরু/শেষ
- প্রথমবার model একবার download (বাংলা ~850 MB / English ~731 MB,
  checksumসহ), তারপর offline। SmartScreen warning দিলে
  "More info → Run anyway"।
- Download: Releases থেকে `hex-dictate.exe`। বিস্তারিত:
  [`windows-dictate/`](windows-dictate/README.md)

![Bengali dictation](docs/hex-dictate-screenshot-bn.png)

![English dictation](docs/hex-dictate-screenshot-en.png)

Verified 2026-12-28 (same code/engine/models): Bengali and English test
speech transcribed with every word correct. Clear speech is near-perfect;
names/numbers/noise can still miss — no model guarantees 100% spelling.

---

A Bengali + English only setup for [Hex](https://github.com/anomalyco/hex)
(open-source speech-to-text by anomalyco). Hex itself is **not** included or
rebranded here — this repo contains the setup scripts, wrappers and config
that make Hex transcribe **only Bengali (bn) and English (en)**, clearly,
with no other languages.

## Models
- **Bengali:** Qwen3-ASR-0.6B Bengali fine-tune GGUF (812 MB, Apache-2.0;
  `sheikhmufrad/Qwen3-ASR-0.6B-Bengali-GGUF`, trained on 1,174 h Bengali,
  reported WER 14.74%). Bengali-only, no punctuation. Import into Hex with
  `hex model import`.
- **English:** Parakeet Unified English (731 MB), via `hex model download`.
- Whisper large-v3-turbo is used only as Hex's dictation Auto model; its
  Bengali spelling tested poor, so file transcription does not use it.

## Settings
In Hex `settings.json`:
- `labs.only_my_languages: true`
- `labs.auto_languages: ["bn", "en"]`
- `transcription: {model: whisper_large_v3_turbo, language: auto}`

"Only my languages" applies to dictation; file transcription keeps plain
Auto, so use the wrappers, which force the right model/language. The
Bengali model must stay on `--language auto` (forced `bn` is rejected).

## Usage
```sh
./install-cloud.sh          # verified Hex download into ./bin (headless/root friendly)
./transcribe-bn <file>      # Bengali audio/video -> Bengali text
./transcribe-en <file>      # English audio/video -> English text
```

## Test results (2026-12-28)
Bengali sample — known text:
"আসসালামু আলাইকুম বস। আমি এখন থেকে শুধু বাংলা আর ইংরেজি ভাষায় স্পষ্টভাবে লিখব। আজ ঢাকার আবহাওয়া খুব সুন্দর, আর আমরা একসাথে কাজ করব।"
Output:
"আসসালামু আলাইকুম বস আমি এখন থেকে শুধু বাংলা আর ইংরেজি ভাষায় স্পষ্টভাবে লিখবো আজ ঢাকার আবহাওয়া খুব সুন্দর আর আমরা একসাথে কাজ করবো"
→ Every word correct; only missing punctuation and colloquial spelling.

English sample — every word correct; only casing/punctuation differed.

Clear speech is near-perfect, but names/numbers/noisy audio can still be
misspelled — no model guarantees zero spelling misses.


## Windows EXE (file transcription, secondary)

`hex-bn-en.exe` (Windows 10/11, 64-bit, ~12 MB) — double-click, pick an
audio file, choose Bengali or English. First run downloads the model once
(Bengali ~850 MB / English ~731 MB), then works offline. Result is shown,
saved as `.txt`, and copied to the clipboard. Source + build steps:
[`windows/`](windows/README.md). Get the exe from Releases.

![Bengali transcription](docs/screenshot-bn.png)

![English transcription](docs/screenshot-en.png)

## Credits
- Hex: https://github.com/anomalyco/hex (all Hex code/binaries belong to
  its authors; get Hex from there)
- Bengali model: sheikhmufrad/Qwen3-ASR-0.6B-Bengali-GGUF (Apache-2.0)
- Setup by SURJO LIVE with Muse, 2026-12-28.
