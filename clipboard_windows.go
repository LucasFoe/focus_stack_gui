//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	procEmptyClipboard             = user32.NewProc("EmptyClipboard")
	procSetClipboardData           = user32.NewProc("SetClipboardData")
	procGetClipboardData           = user32.NewProc("GetClipboardData")
	procIsClipboardFormatAvailable = user32.NewProc("IsClipboardFormatAvailable")
	procGlobalAlloc                = kernel32.NewProc("GlobalAlloc")
	procGlobalLock                 = kernel32.NewProc("GlobalLock")
	procGlobalUnlock               = kernel32.NewProc("GlobalUnlock")
	procGlobalFree                 = kernel32.NewProc("GlobalFree")
	procDragQueryFileW             = shell32.NewProc("DragQueryFileW")
)

const (
	cfHDrop      = 15
	gmemMoveable = 0x0002
	gmemZeroInit = 0x0040
)

type dropFiles struct {
	pFiles uint32
	ptX    int32
	ptY    int32
	fNC    int32
	fWide  int32
}

// CopyFileToClipboard puts path on the Windows clipboard as CF_HDROP
// (matching File Explorer Ctrl+C so it can be pasted anywhere).
func (a *App) CopyFileToClipboard(path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("empty file path")
	}
	absPath, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return err
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("cannot copy a directory")
	}

	// UTF-16 double-null-terminated file list.
	utf16Chars := utf16.Encode([]rune(absPath))
	utf16Chars = append(utf16Chars, 0, 0)

	headerSize := int(unsafe.Sizeof(dropFiles{}))
	totalBytes := uintptr(headerSize + len(utf16Chars)*2)

	hMem, _, err := procGlobalAlloc.Call(gmemMoveable|gmemZeroInit, totalBytes)
	if hMem == 0 {
		return fmt.Errorf("GlobalAlloc failed: %w", err)
	}
	ptr, _, err := procGlobalLock.Call(hMem)
	if ptr == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("GlobalLock failed: %w", err)
	}

	df := (*dropFiles)(unsafe.Pointer(ptr))
	df.pFiles = uint32(headerSize)
	df.fWide = 1

	dst := unsafe.Slice((*uint16)(unsafe.Add(unsafe.Pointer(ptr), headerSize)), len(utf16Chars))
	copy(dst, utf16Chars)
	procGlobalUnlock.Call(hMem)

	ok, _, _ := procOpenClipboard.Call(0)
	if ok == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("failed to open clipboard")
	}
	defer procCloseClipboard.Call()

	procEmptyClipboard.Call()
	r, _, _ := procSetClipboardData.Call(cfHDrop, hMem)
	if r == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("SetClipboardData failed")
	}
	// On success, the clipboard owns hMem; do not free it.
	return nil
}

// GetClipboardFiles reads CF_HDROP file paths from the Windows clipboard.
func (a *App) GetClipboardFiles() ([]string, error) {
	avail, _, _ := procIsClipboardFormatAvailable.Call(cfHDrop)
	if avail == 0 {
		return []string{}, nil
	}
	ok, _, _ := procOpenClipboard.Call(0)
	if ok == 0 {
		return nil, fmt.Errorf("failed to open clipboard")
	}
	defer procCloseClipboard.Call()

	hDrop, _, _ := procGetClipboardData.Call(cfHDrop)
	if hDrop == 0 {
		return []string{}, nil
	}

	count, _, _ := procDragQueryFileW.Call(hDrop, 0xFFFFFFFF, 0, 0)
	files := make([]string, 0, int(count))
	for i := uintptr(0); i < count; i++ {
		charLen, _, _ := procDragQueryFileW.Call(hDrop, i, 0, 0)
		if charLen == 0 {
			continue
		}
		buf := make([]uint16, charLen+1)
		procDragQueryFileW.Call(hDrop, i, uintptr(unsafe.Pointer(&buf[0])), charLen+1)
		files = append(files, syscall.UTF16ToString(buf))
	}
	return files, nil
}
