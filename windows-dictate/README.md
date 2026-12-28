# hex-dictate.exe — GUI LIVE DICTATION software (বাংলা + English)

Proper Windows GUI software — **no CMD/console window**. Everything is
inside the software window: model download progress bar, বাংলা/English
buttons, mic level bar, recording/transcribing status, last transcript,
hotkey help, settings (always-on-top, beep). Closing the window (X)
**minimizes to the system tray** and it keeps running — hotkeys still
work. Real quit: tray icon right-click → Exit.

মুখে বলুন, লেখা cursor-এর জায়গায় বসে যাবে — browser, Notepad,
যেকোনো জায়গায়। Speak, and the text is typed wherever your cursor is.

## ব্যবহার / How to use
1. `hex-dictate.exe` double-click করুন (Releases থেকে download করুন)।
   SmartScreen warning দিলে "More info → Run anyway"।
2. প্রথমবার বাংলা model window-র ভিতরে progress barসহ download হবে
   (~850 MB, একবারই, মাঝপথে থামলে resume হবে)। "Ready" দেখালে তৈরি।
   English model (~731 MB) প্রথম F10 ব্যবহারে download হবে।
3. যেখানে লিখতে চান সেখানে cursor রাখুন (browser / Notepad / যেকোনো app)।
4. **F9 চেপে ধরে বাংলা বলুন, ছেড়ে দিলেই লেখা বসবে** (hold-to-talk)।
   অথবা F9 একবার চাপুন → বলুন → আবার F9 চাপুন (toggle)। দুইটাই কাজ করে।
5. **F10** = English, একইভাবে hold বা toggle।
6. Backup key: **Ctrl+Alt+B** = বাংলা, **Ctrl+Alt+E** = English
   (laptop-এ F9/F10-এ Fn লাগলে এগুলো ব্যবহার করুন)। Window-র
   বাংলা/English button দিয়েও বলা যায়।
7. বলার সময় window-র mic level bar নড়বে — না নড়লে mic mute/permission
   দেখুন (Settings → Privacy & security → Microphone → ON)।
8. কিছু শোনা না গেলে window-তে message দেখাবে। লেখা cursor-এ না বসলে
   clipboard-এ থাকে — Ctrl+V চাপুন। শেষ লেখা window-তেই দেখা যায়।
9. Window বন্ধ (X) = tray-তে minimize, চলতে থাকে। Tray right-click:
   Open / বাংলা / English / Exit।
10. **Desktop icon + automatic run:** প্রথমবার চালালেই Desktop-এ
    "Hex Dictate (বাংলা-English)" icon বানানো হয় (microphone + অ icon)
    আর Windows চালু হইলে software নিজে নিজে tray-তে চালু হয় —
    বারবার exe-তে click করতে হবে না। Window-তে "Desktop icon বানাও"
    button আর "Windows চালু হইলে automatic run" checkbox (default ON)
    আছে। Icon-এ click করলে চলমান software-এর window-ই সামনে আসবে,
    দ্বিতীয় copy চালু হবে না। EXE অন্য জায়গায় সরালে shortcut/auto-run
    নিজে নিজে update হবে।
11. **সমস্যা হইলে "Test করো" button** চাপুন — mic, model
    (Available আছে/নাই + checksum), engine, নমুনা বাংলা লেখা —
    কোনটা ✓ কোনটা ✗ window-তেই দেখাবে। **Cancel button** দিয়ে
    download/লেখা বানানো যেকোনো সময় থামানো যায়; window কখনো
    "Not Responding" হবে না — সব ভারী কাজ background-এ, timer
    চলতে থাকে।
12. **Model অবস্থা:** window-তে দুই model-এর জন্যই দেখাবে
    "বাংলা model: Available আছে ✓ (ready)" অথবা "Available নাই"।
    না থাকলে পাশে "Download করো" button (progress window-তেই);
    থাকলে button disabled "Ready ✓" — download লাগবে না।

13. **v1.2.0 — "Not Responding" freeze fix:** আগের version window
    খুলে "চালু হচ্ছে…" অবস্থায় আটকাইয়া যাইতো (Go goroutine OS
    thread বদলাইলে Win32 window-র message pump অন্য thread-এ চলে
    যাইতো)। এখন UI thread lock করা, window ১ সেকেন্ডের আগেই
    খোলে, চালু হওয়ার সময় spinner + সেকেন্ড + কোন step চলতেছে
    দেখায়, ১০ সেকেন্ডের বেশি লাগলে watchdog বাংলায় জানায়।
    পুরনো আটকানো copy চলতে থাকলে নতুনটা নিজে ওইটা বন্ধ করে
    চালু হয় — Task Manager লাগবে না। Title-এ version দেখা যায়
    (v1.2.0)। ছোট screen / বেশি DPI-তেও window fit হয়, scroll
    করা যায়। যেকোনো error হইলে বাংলায় message + log, app
    crash/freeze হবে না।
14. **সব অপশন:** Window-তে Minimize (taskbar), Tray-তে
    minimize, Exit / পুরোপুরি বন্ধ button। Tray icon right-click:
    Open, বাংলা, English, Hotkey pause/resume, Settings, Test করো,
    Minimize, Update, About, Restart, Uninstall, Exit। Hotkey
    বদলানো যায় (বাংলা F9/F8/F7/F6, English F10/F11/F12/F5 — button
    চাপলেই পরেরটা), mic বেছে নেওয়া যায় (Default বা নির্দিষ্ট mic),
    Log folder / Model folder খোলা যায়, Model মুছে ~1.6 GB জায়গা
    খালি করা যায়, Update check GitHub release দেখে, About-এ
    version/credit।
15. **Uninstall:** window-র লালচে Uninstall button, tray menu, অথবা
    Windows Settings → Apps → "Hex Dictate" → Uninstall। Confirm
    dialog-এ কী কী মুছবে লেখা থাকে: desktop icon, autostart,
    settings/log/engine, Apps entry, আর exe file নিজেই। Model
    রাখবেন (Yes/No বেছে নিন — No দিলে model থাকবে, আবার install
    করলে download লাগবে না; Yes দিলে model-সহ সব মুছবে)।

![All options](../docs/hex-dictate-gui-options.png)

Model থাকে `%LOCALAPPDATA%\hex-bn-en\models`-এ (hex-bn-en.exe-র সাথে
shared)। একবারে সর্বোচ্চ ~2 মিনিট; ছোট বাক্যে বললে spelling সবচেয়ে
পরিষ্কার। Bengali model-এ punctuation আসে না। নাম/সংখ্যা/শোরগোলে মাঝে
মাঝে ভুল হতে পারে — কোনো model-ই 100% spelling guarantee দেয় না।
সমস্যা হলে exe-র পাশের `hex-dictate.log` দেখুন (window-র "Log খোলো")।

## Screenshots
![Ready](../docs/hex-dictate-gui-ready.png)
![Recording](../docs/hex-dictate-gui-recording.png)
![Download](../docs/hex-dictate-gui-download.png)
![Done](../docs/hex-dictate-gui-done.png)
![Model available / not available](../docs/hex-dictate-gui-models.png)
![No models yet — Download buttons](../docs/hex-dictate-gui-models-none.png)
![App icon](../docs/hex-dictate-icon-preview.png)
![Self-test](../docs/hex-dictate-gui-selftest.png)

## How it works
- GUI-subsystem exe (no console), Win32 window + tray icon, stdlib-only
  Go, no cgo. Low-level keyboard hook sees key down AND up, so both
  hold-to-talk and tap-to-toggle work; F9/F10 are swallowed so they
  don't trigger app menus.
- Microphone: winmm waveIn, multi-buffer (100 ms) with live level meter,
  format fallback (16k/44.1k/48k, mono/stereo) converted to 16 kHz mono.
  Silent/too-quiet audio is rejected with a clear message instead of
  pasting nothing (or hallucinated text).
- Embedded transcribe.cpp engine (MIT, handy-computer); transcript
  pasted at the cursor via clipboard + Ctrl+V (previous clipboard
  restored). Empty transcript in one language tries the other model.
- Bengali model: sheikhmufrad/Qwen3-ASR-0.6B-Bengali-GGUF (Apache-2.0).
  English model: handy-computer/parakeet-unified-en-0.6b-gguf
  (Apache-2.0). Both SHA-256 checksum-verified after download.
- Beeps: high = recording, mid = writing, double-high = done,
  low/double = error/nothing heard. Logged to `hex-dictate.log`.

## Not-Responding fix (2026-12-29, Boss's real-Windows report)
Boss: model download-এর পর app "Not Responding", voice-এ কিছু হয় না।
Causes: mic open/stop sleeps ran on the UI thread (froze the pump,
Windows can kill the keyboard hook -> F9 dead), engine transcription
had NO timeout (a hang = busy forever), download had no stall
timeout, corrupt/partial model counted as available.
Fixes: all heavy work in worker goroutines (mic, download, verify,
transcription, first-run setup); engine timeout + Cancel kills it;
download stall watchdog + resume; model size+GGUF magic check,
corrupt file moved aside for re-download; mic no-frames watchdog;
UI heartbeat timer + periodic hook re-install; level/tray update
coalescing; log in BOTH exe folder and %LOCALAPPDATA%; built-in
"Test করো" self-test (mic/model SHA/engine/sample transcription).
Server fresh-state run before upload: model downloaded through the
app itself (resume after interruption verified), then bn+en
transcription — see root README test notes.

## Tested first, then uploaded (2026-12-29)
- Unit tests (`logic_test.go`): hold-to-talk, tap-toggle, auto-repeat,
  busy, RMS, resample — pass.
- Real EXE under Wine, `--test` through the same pipeline:
  - Bengali → "আসসালামু আলাইকুম বস আমি এখন থেকে শুধু বাংলা আর ইংরেজি
    ভাষায় স্পষ্টভাবে লিখবো আজ ঢাকার আবহাওয়া খুব সুন্দর আর আমরা একসাথে
    কাজ করবো" — every word correct.
  - English → "Hello boss. From now on I will transcribe only Bengali
    and English. Clearly and with correct spelling, the weather in
    Dhaka is beautiful today." — every word correct.
  - Silence: Bengali model alone hallucinates on silence, so the app
    gates on mic level and shows a clear message instead.
- GUI window run under Wine + screenshots above. PE subsystem = GUI.
- Honest limit: real-Windows mic/hook/paste need the user's one
  confirmation on his PC; the log shows exactly what happened.

## Build
```sh
./build.sh   # make_icon.py + windres (.ico resource) + go build
go test ./...
```
Icon: `hex-dictate.ico` (16/32/48/64/128/256, original art by
`make_icon.py`) embedded in the EXE — window, taskbar, tray আর
Desktop shortcut সব জায়গায় একই icon।

Unsigned exe: SmartScreen may warn — "More info" → "Run anyway".
