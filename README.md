# Hex BN+EN — Bengali + English LIVE DICTATION (মুখে বলুন, লেখা হবে)

## 🎙️ hex-dictate.exe — GUI software, মুখে বলুন, cursor-এর জায়গায় লেখা বসবে

Windows 10/11 (64-bit)-এর proper **GUI software** (কোনো CMD/console না):
সবকিছু software window-র ভিতরে — model download progress bar, বাংলা/English
button, mic level bar, recording status, শেষ লেখা, settings। Window বন্ধ (X)
করলে **system tray-তে minimize** হয়ে চলতে থাকে, hotkey কাজ করে; পুরোপুরি
বন্ধ করতে tray icon right-click → Exit। শুধু **বাংলা + English**।

- **F9 চেপে ধরে বাংলা বলুন, ছেড়ে দিলেই লেখা** (hold-to-talk) — অথবা
  F9 একবার চাপুন, বলুন, আবার F9 চাপুন (toggle)। দুইটাই কাজ করে।
- **F10** = English (hold বা toggle)। Backup: **Ctrl+Alt+B / Ctrl+Alt+E**,
  অথবা window-র button।
- প্রথমবার বাংলা model window-র ভিতরেই progress barসহ download হয়
  (~850 MB, একবারই, resumable, checksumসহ); English (~731 MB) প্রথম
  F10-এ। তারপর offline। SmartScreen warning দিলে "More info → Run anyway"।
- কিছু শোনা না গেলে window-তে পরিষ্কার message দেখাবে; লেখা না বসলে
  clipboard-এ থাকবে, Ctrl+V চাপলেই হবে। Log: exe-র পাশে `hex-dictate.log`।
- **Desktop icon + automatic run:** প্রথমবার চালালেই Desktop-এ
  microphone+অ iconসহ shortcut বানানো হয়, Windows চালু হইলে
  নিজে নিজে tray-তে চালু হয়। Window-তে model অবস্থাও দেখাবে:
  "Available আছে ✓" নাকি "Available নাই" + Download button।
- Download: Releases থেকে `hex-dictate.exe`। বিস্তারিত:
  [`windows-dictate/`](windows-dictate/README.md)

- **সব অপশন (v1.1.0, 2026-12-29):** Minimize (taskbar) + Tray-তে
  minimize + Exit button; tray right-click-এ Open, বাংলা, English,
  Hotkey pause/resume, Settings, Test করো, Minimize, Update, About,
  Restart, Uninstall, Exit। Window-তে hotkey বদলানো (বাংলা
  F9/F8/F7/F6, English F10/F11/F12/F5), mic বেছে নেওয়া, Log/Model
  folder খোলা, Model মুছে জায়গা খালি করা, Update check (GitHub
  release), About/version। **Uninstall:** window/tray থেকে অথবা
  Windows Settings → Apps → Hex Dictate → Uninstall; confirm dialog-এ
  কী কী মুছবে দেখায়, model রাখা/মোছা বেছে নেওয়া যায়; desktop icon,
  autostart, settings/log, Apps entry আর exe নিজেই মুছে যায়।

![All options](docs/hex-dictate-gui-options.png)

![Hex Dictate GUI ready](docs/hex-dictate-gui-ready.png)

![Recording with mic level](docs/hex-dictate-gui-recording.png)

![Model download progress](docs/hex-dictate-gui-download.png)

![Text pasted at cursor](docs/hex-dictate-gui-done.png)

![Model available / not available](docs/hex-dictate-gui-models.png)

![App icon](docs/hex-dictate-icon-preview.png)
![Self-test](docs/hex-dictate-gui-selftest.png)

Not Responding fix (2026-12-29): সব ভারী কাজ background-এ (window
কখনো freeze হবে না), engine timeout + Cancel button, model নষ্ট
হইলে নিজে ধরে আবার download, আর "Test করো" self-test button
(mic/model/engine যাচাই)। Server-এ fresh state-এ app দিয়াই model
download (বাংলা 850MB resumeসহ ~4.9 মিনিট, English 731MB ~4.9
মিনিট, checksum ঠিক) তারপর বাংলা+English transcription test করা।

Tested first, then uploaded (2026-12-29): GUI build run under Wine,
hold/toggle logic unit-tested, Bengali and English test speech through
the real EXE transcribed with every word correct. Clear speech is near-perfect;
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
