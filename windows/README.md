# hex-bn-en.exe — Windows app

Bengali + English speech-to-text for Windows 10/11 (64-bit), one file.

## Use
1. Download `hex-bn-en.exe` (Releases, or ask for the file).
2. Double-click it, or drag an audio file onto it.
3. Choose 1 = Bengali (বাংলা) or 2 = English.
4. First run downloads that language's model once
   (Bengali ~850 MB, English ~731 MB) to
   `%LOCALAPPDATA%\hex-bn-en\models`, with progress + checksum.
5. Result shows on screen, is saved as `<audio>.txt` next to your audio,
   and copied to the clipboard.

WAV files of any sample rate work directly. MP3/M4A/OGG/FLAC need
`ffmpeg` installed and on PATH.

## How it works
- Engine: [transcribe.cpp](https://github.com/handy-computer/transcribe.cpp)
  (MIT) cross-compiled for Windows and embedded in the exe.
- Bengali model: sheikhmufrad/Qwen3-ASR-0.6B-Bengali-GGUF (Apache-2.0) —
  the same model as the cloud Hex setup, every word correct on clear speech.
- English model: handy-computer/parakeet-unified-en-0.6b-gguf (Apache-2.0).
- Wrapper: `main.go` (Go, stdlib only).

## Build
```sh
# 1. build the engine for Windows (llvm-mingw or mingw-w64)
git clone https://github.com/handy-computer/transcribe.cpp
cmake -S transcribe.cpp -B build-win -DCMAKE_SYSTEM_NAME=Windows \
  -DCMAKE_C_COMPILER=x86_64-w64-mingw32-clang \
  -DCMAKE_CXX_COMPILER=x86_64-w64-mingw32-clang++ \
  -DTRANSCRIBE_BUILD_TESTS=OFF -DCMAKE_BUILD_TYPE=Release \
  -DCMAKE_EXE_LINKER_FLAGS="-static"
cmake --build build-win -j4 --target transcribe-cli
cp build-win/bin/transcribe-cli.exe windows/engine/

# 2. build the app
cd windows
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o hex-bn-en.exe .
```

Note: the exe is unsigned, so Windows SmartScreen may warn on first run —
choose "More info" -> "Run anyway".
