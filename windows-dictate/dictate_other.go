//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
)

// Non-Windows stub so the shared transcription code can be tested on
// Linux with the Linux build of the same engine (HEX_ENGINE env var).
// Real dictation (hotkey/mic/paste) is Windows-only.

func ensureEngine(dir string) (string, error) {
	return "", fmt.Errorf("set HEX_ENGINE to a transcribe-cli binary")
}

func hideWindow(cmd *exec.Cmd) {}

func runDictation() {
	fmt.Println("hex-dictate runs on Windows. Here: --test <file.wav> <bn|en>")
	os.Exit(2)
}
