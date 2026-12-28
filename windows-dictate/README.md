# hex-dictate.exe — LIVE DICTATION (বাংলা + English)

মুখে বলুন, লেখা cursor-এর জায়গায় বসে যাবে — browser, Notepad,
যেকোনো জায়গায়। Speak, and the text is typed wherever your cursor is:
browser, Notepad, anywhere on Windows 10/11 (64-bit).

## ব্যবহার / How to use
1. `hex-dictate.exe` double-click করুন (Releases থেকে download করুন)।
   SmartScreen warning দিলে "More info → Run anyway"।
2. যেখানে লিখতে চান সেখানে cursor রাখুন (browser / Notepad / যেকোনো app)।
3. **F9** চাপুন → বাংলা বলুন → আবার **F9** চাপুন → লেখা ওখানেই বসে যাবে।
4. **F10** চাপুন → Speak English → আবার **F10** → text appears at cursor.
5. Backup key: **Ctrl+Alt+B** = বাংলা, **Ctrl+Alt+E** = English
   (F9/F10 অন্য app নিয়ে নিলে এগুলো কাজ করবে)।
6. Tray icon (ঘড়ির পাশে) right-click = menu / Exit.
   Console window minimize করে রাখতে পারেন।

প্রথমবার কোনো ভাষা ব্যবহার করলে সেই ভাষার model একবার download হবে
(বাংলা ~850 MB / English ~731 MB, checksum যাচাইসহ), তারপর offline-ই চলবে।
Model থাকে `%LOCALAPPDATA%\hex-bn-en\models`-এ (hex-bn-en.exe-র সাথে shared,
আগে download করা থাকলে আবার নামবে না)।

একবারে সর্বোচ্চ ~2 মিনিট বলা যাবে; ছোট ছোট বাক্যে বললে সবচেয়ে পরিষ্কার
spelling আসে। Bengali model-এ punctuation আসে না। নাম/সংখ্যা/শোরগোলে
মাঝে মাঝে ভুল হতে পারে — কোনো model-ই 100% spelling guarantee দেয় না।
Microphone permission লাগবে: Settings → Privacy → Microphone।

## How it works
- Global hotkey (RegisterHotKey) → microphone recording (winmm waveIn,
  16 kHz mono) → embedded [transcribe.cpp](https://github.com/handy-computer/transcribe.cpp)
  engine (MIT) → transcript pasted at the cursor via clipboard + Ctrl+V
  (your previous clipboard text is restored afterwards).
- Bengali model: sheikhmufrad/Qwen3-ASR-0.6B-Bengali-GGUF (Apache-2.0).
- English model: handy-computer/parakeet-unified-en-0.6b-gguf (Apache-2.0).
- Wrapper: Go, stdlib only (`main.go`, `dictate_windows.go`), no cgo.
- Beeps: high = recording started, mid = writing, higher = done,
  low = error. Tray tooltip shows the current state.

## Verified test (2026-12-28, same code + same engine/models)
- Bengali sample → "আসসালামু আলাইকুম বস আমি এখন থেকে শুধু বাংলা আর
  ইংরেজি ভাষায় স্পষ্টভাবে লিখবো আজ ঢাকার আবহাওয়া খুব সুন্দর আর আমরা
  একসাথে কাজ করবো" — every word correct.
- English sample → "Hello boss! From now on I will transcribe only
  Bengali and English. Clearly and with correct spelling, the weather
  in Dhaka is beautiful today." — every word correct.
- `--test <file.wav> <bn|en>` mode runs that same transcription path.
- Honest limit: hotkey/mic/paste were cross-compiled and code-reviewed
  from Linux; they still need one real-Windows confirmation by the user.

## Build
```sh
# engine: see ../windows/README.md (transcribe-cli.exe into engine/)
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o hex-dictate.exe .
```

Unsigned exe: Windows SmartScreen may warn on first run —
"More info" → "Run anyway".
