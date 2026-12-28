# Hex — Bengali + English only (cloud VM)

Configured 2026-12-28 at Boss's request: Hex in Muse's cloud transcribes
**only Bengali (bn) and English (en)**. No other languages are used.

## Models installed
- **Bengali:** `custom-908175e58af8184e` — Qwen3-ASR-0.6B Bengali fine-tune
  (GGUF Q8_0, 812 MB, Apache-2.0; sheikhmufrad/Qwen3-ASR-0.6B-Bengali-GGUF,
  trained on 1,174 h Bengali; reported WER 14.74%). Bengali-only model,
  no punctuation. Imported into Hex with `hex model import`.
  Source file kept at `models-import/Qwen3-ASR-0.6B-Bengali-Q8_0.gguf`
  (sha256 908175e58af8184eae84c7da45b878d28fff2a370491dfd53c02b81c79cb42b6).
- **English:** `parakeet_unified_en` — Parakeet Unified English (731 MB).
- Also installed: `whisper_large_v3_turbo` (886 MB) — used only as Hex's
  dictation Auto model (see settings); its Bengali spelling was poor in
  tests, so file transcription does NOT use it.

## Hex settings (`support/settings.json`)
- `labs.only_my_languages: true`
- `labs.auto_languages: ["bn", "en"]`
- `transcription: {model: whisper_large_v3_turbo, language: auto}`
  (dictation Auto picks only among Bengali/English; validated by running
  the Hex service as a non-root user with these settings — accepted as
  "Whisper large-v3-turbo (auto)").
- Note: "Only my languages" applies to dictation; file transcription keeps
  plain Auto, so for files always use the wrappers below, which force the
  right model/language. The Bengali model must stay on `--language auto`
  (it is Bengali-only; forced bn is rejected by the engine).

## Usage (exact commands)
```sh
# Bengali file -> Bengali text
~/workspace/tools/hex/transcribe-bn <audio-or-video-file>

# English file -> English text
~/workspace/tools/hex/transcribe-en <audio-or-video-file>

# Raw equivalents
~/workspace/tools/hex/hex transcribe --model custom-908175e58af8184e --language auto <file>
~/workspace/tools/hex/hex transcribe --model parakeet_unified_en --language en <file>
~/workspace/tools/hex/hex model status custom-908175e58af8184e
```

## Test results (2026-12-28, real runs in this VM)
Bengali TTS sample, known text:
"আসসালামু আলাইকুম বস। আমি এখন থেকে শুধু বাংলা আর ইংরেজি ভাষায় স্পষ্টভাবে লিখব। আজ ঢাকার আবহাওয়া খুব সুন্দর, আর আমরা একসাথে কাজ করব।"
Output:
"আসসালামু আলাইকুম বস আমি এখন থেকে শুধু বাংলা আর ইংরেজি ভাষায় স্পষ্টভাবে লিখবো আজ ঢাকার আবহাওয়া খুব সুন্দর আর আমরা একসাথে কাজ করবো"
→ Every word correct; only missing punctuation and লিখবো/করবো colloquial
spelling instead of লিখব/করব.

Bengali human sample (Wikimedia voice intro, 29 s) output was clear,
coherent Bengali with only minor errors (e.g. চৌবিশে for চব্বিশে).
Whisper large-v3-turbo on the same samples produced garbled, misspelled,
mixed-script text — that is why Bengali uses the Qwen fine-tune instead.

English TTS sample, known text:
"Hello Boss. From now on I will transcribe only Bengali and English, clearly and with correct spelling. The weather in Dhaka is beautiful today."
Output:
"Hello boss. From now on I will transcribe only Bengali and English. Clearly and with correct spelling, the weather in Dhaka is beautiful today."
→ Every word correct; only "boss" lower-case and punctuation placement differ.
English human sample (Mitch Kapor voice intro): all words correct except
the name spelled "Capor" instead of "Kapor".

## Limits
- Not perfect, and no speech model is: names, numbers and unclear/noisy
  speech can still be misspelled. Clear speech = near-perfect in both tests.
- Bengali model: no punctuation; dictate/transcribe in bursts under ~30-40 s
  of continuous speech where possible.
- Headless cloud VM, running as root: Hex app/service refuses root and there
  is no mic/desktop, so live shortcut dictation/paste does not work here.
  File transcription works fully (Bengali ~1 min per clip on CPU).
