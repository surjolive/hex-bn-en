package main

// Windows .lnk (Shell Link) writer/parser — pure Go, no COM needed.
// Boss asked for a desktop icon he can click instead of hunting for
// the EXE. The shortcut points at the EXE, uses the EXE's embedded
// icon, and starts in the EXE's folder. Format: [MS-SHLLINK].

import (
	"bytes"
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

const (
	lnkHasLinkInfo     = 0x00000002
	lnkHasName         = 0x00000004
	lnkHasWorkingDir   = 0x00000010
	lnkHasArguments    = 0x00000020
	lnkHasIconLocation = 0x00000040
	lnkIsUnicode       = 0x00000080
)

// buildLNK returns the bytes of a .lnk file.
// target: full path to hex-dictate.exe; iconPath: file holding the
// icon (the EXE itself, icon index 0).
func buildLNK(target, args, workDir, iconPath, description string) []byte {
	var b bytes.Buffer
	w32 := func(v uint32) { binary.Write(&b, binary.LittleEndian, v) }
	w16 := func(v uint16) { binary.Write(&b, binary.LittleEndian, v) }

	// ShellLinkHeader (76 bytes)
	w32(0x0000004C)
	b.Write([]byte{0x01, 0x14, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00,
		0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}) // LinkCLSID
	flags := uint32(lnkHasLinkInfo | lnkHasName | lnkHasWorkingDir | lnkHasIconLocation | lnkIsUnicode)
	if args != "" {
		flags |= lnkHasArguments
	}
	w32(flags)
	w32(0x20) // FileAttributes: ARCHIVE
	for i := 0; i < 3; i++ {
		w32(0)
		w32(0) // creation/access/write FILETIME (unset)
	}
	w32(0) // FileSize
	w32(0) // IconIndex
	w32(1) // ShowCommand: SW_SHOWNORMAL
	w16(0) // HotKey
	w16(0) // Reserved1
	w32(0) // Reserved2
	w32(0) // Reserved3

	// LinkInfo with LocalBasePath (ANSI; target paths with Bengali
	// folder names still resolve via the Unicode StringData below
	// only if Explorer falls back — so also keep target ASCII-safe
	// by writing the path as-is; Windows accepts UTF-8 bytes here
	// poorly, hence description/workdir/icon are Unicode).
	localBase := append([]byte(target), 0)
	suffix := []byte{0}
	volumeIDSize := uint32(0x11) // header + empty label
	headerSize := uint32(0x1C)
	volOff := headerSize
	baseOff := volOff + volumeIDSize
	suffixOff := baseOff + uint32(len(localBase))
	linkInfoSize := suffixOff + uint32(len(suffix))
	w32(linkInfoSize)
	w32(headerSize)
	w32(1) // VolumeIDAndLocalBasePath
	w32(volOff)
	w32(baseOff)
	w32(0) // CommonNetworkRelativeLinkOffset
	w32(suffixOff)
	// VolumeID
	w32(volumeIDSize)
	w32(3) // DRIVE_FIXED
	w32(0) // serial
	w32(0x10)
	b.WriteByte(0) // empty label
	b.Write(localBase)
	b.Write(suffix)

	// StringData (Unicode, count-prefixed, no NUL)
	str := func(s string) {
		u := utf16.Encode([]rune(s))
		w16(uint16(len(u)))
		for _, c := range u {
			w16(c)
		}
	}
	str(description) // NAME_STRING
	str(workDir)     // WORKING_DIR
	if args != "" {
		str(args) // COMMAND_LINE_ARGUMENTS
	}
	str(iconPath) // ICON_LOCATION

	w32(0) // ExtraData terminal block
	return b.Bytes()
}

// lnkTarget extracts LocalBasePath from a .lnk we (or Windows) wrote,
// to detect "EXE was moved" and refresh the shortcut. Returns "" if
// it cannot be parsed.
func lnkTarget(data []byte) string {
	if len(data) < 76 {
		return ""
	}
	flags := binary.LittleEndian.Uint32(data[20:])
	off := 76
	if flags&0x1 != 0 { // HasLinkTargetIDList
		if off+2 > len(data) {
			return ""
		}
		off += 2 + int(binary.LittleEndian.Uint16(data[off:]))
	}
	if flags&lnkHasLinkInfo == 0 || off+28 > len(data) {
		return ""
	}
	li := data[off:]
	size := int(binary.LittleEndian.Uint32(li))
	if size <= 0 || size > len(li) {
		size = len(li)
	}
	baseOff := int(binary.LittleEndian.Uint32(li[16:]))
	if baseOff <= 0 || baseOff >= size {
		return ""
	}
	end := bytes.IndexByte(li[baseOff:size], 0)
	if end < 0 {
		return ""
	}
	return strings.TrimSpace(string(li[baseOff : baseOff+end]))
}
