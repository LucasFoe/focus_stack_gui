//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	shell32                    = syscall.NewLazyDLL("shell32.dll")
	ole32                      = syscall.NewLazyDLL("ole32.dll")
	procOleInitialize          = ole32.NewProc("OleInitialize")
	procOleUninitialize        = ole32.NewProc("OleUninitialize")
	procILCreateFromPathW      = shell32.NewProc("ILCreateFromPathW")
	procILFindLastID           = shell32.NewProc("ILFindLastID")
	procILFree                 = shell32.NewProc("ILFree")
	procSHCreateDataObject     = shell32.NewProc("SHCreateDataObject")
	procSHDoDragDrop           = shell32.NewProc("SHDoDragDrop")
	procGetForegroundWindow    = user32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcess = user32.NewProc("GetWindowThreadProcessId")
	procAttachThreadInput      = user32.NewProc("AttachThreadInput")
	procReleaseCapture         = user32.NewProc("ReleaseCapture")
	procGetAsyncKeyState       = user32.NewProc("GetAsyncKeyState")
	procGetCurrentThreadId     = kernel32.NewProc("GetCurrentThreadId")
)

const (
	dropEffectCopy   = 1
	dropEffectLink   = 4
	vkLButton        = 0x01
	dragDropSDrop    = 0x00040100
	dragDropSCancel  = 0x00040101
)

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// IID_IDataObject {0000010E-0000-0000-C000-000000000046}
var iidIDataObject = guid{
	Data1: 0x0000010e,
	Data2: 0x0000,
	Data3: 0x0000,
	Data4: [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46},
}

// releaseCOM calls IUnknown::Release (vtable index 2) on a COM interface pointer.
func releaseCOM(p uintptr) {
	if p == 0 {
		return
	}
	vtable := *(*uintptr)(unsafe.Pointer(p))
	releaseFn := *(*uintptr)(unsafe.Pointer(vtable + 2*unsafe.Sizeof(uintptr(0))))
	syscall.SyscallN(releaseFn, p)
}

// DragFileOut initiates a native Windows OLE file drag-and-drop operation
// so the user can drop the file into Explorer, Photoshop, email, etc.
func (a *App) DragFileOut(path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("empty file path")
	}
	absPath, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return err
	}
	st, err := os.Stat(absPath)
	if err != nil {
		return err
	}
	if st.IsDir() {
		return fmt.Errorf("cannot drag a directory")
	}

	errCh := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		hrOle, _, _ := procOleInitialize.Call(0)
		if int32(hrOle) < 0 {
			errCh <- fmt.Errorf("OleInitialize failed (hr=0x%08x)", uint32(hrOle))
			return
		}
		defer procOleUninitialize.Call()

		// Check if left mouse button is still pressed before initiating drag.
		keyState, _, _ := procGetAsyncKeyState.Call(vkLButton)
		if keyState&0x8000 == 0 {
			errCh <- nil
			return
		}

		// Attach temporarily to the foreground window thread so ReleaseCapture()
		// takes mouse capture back from WebView2 and SHDoDragDrop receives drag events.
		hwnd, _, _ := procGetForegroundWindow.Call()
		curTID, _, _ := procGetCurrentThreadId.Call()
		var fgTID uintptr
		if hwnd != 0 {
			fgTID, _, _ = procGetWindowThreadProcess.Call(hwnd, 0)
		}
		attached := false
		if fgTID != 0 && fgTID != curTID {
			ok, _, _ := procAttachThreadInput.Call(curTID, fgTID, 1)
			attached = ok != 0
		}
		if attached {
			defer procAttachThreadInput.Call(curTID, fgTID, 0)
		}
		procReleaseCapture.Call()

		pPtr, err := syscall.UTF16PtrFromString(absPath)
		if err != nil {
			errCh <- err
			return
		}
		fullPIDL, _, _ := procILCreateFromPathW.Call(uintptr(unsafe.Pointer(pPtr)))
		if fullPIDL == 0 {
			errCh <- fmt.Errorf("failed to resolve shell path: %s", absPath)
			return
		}
		defer procILFree.Call(fullPIDL)

		childPIDL, _, _ := procILFindLastID.Call(fullPIDL)
		if childPIDL == 0 {
			errCh <- fmt.Errorf("failed to resolve file item id: %s", absPath)
			return
		}
		// Copy parent directory PIDL by creating it from filepath.Dir so fullPIDL keeps childPIDL valid.
		dirPtr, err := syscall.UTF16PtrFromString(filepath.Dir(absPath))
		if err != nil {
			errCh <- err
			return
		}
		dirPIDL, _, _ := procILCreateFromPathW.Call(uintptr(unsafe.Pointer(dirPtr)))
		if dirPIDL == 0 {
			errCh <- fmt.Errorf("failed to resolve parent folder: %s", filepath.Dir(absPath))
			return
		}
		defer procILFree.Call(dirPIDL)

		var dataObj uintptr
		apidl := []uintptr{childPIDL}
		hr, _, _ := procSHCreateDataObject.Call(
			dirPIDL,
			1,
			uintptr(unsafe.Pointer(&apidl[0])),
			0,
			uintptr(unsafe.Pointer(&iidIDataObject)),
			uintptr(unsafe.Pointer(&dataObj)),
		)
		if int32(hr) < 0 || dataObj == 0 {
			errCh <- fmt.Errorf("SHCreateDataObject failed (hr=0x%08x)", uint32(hr))
			return
		}
		defer releaseCOM(dataObj)

		var effect uint32
		hrDrop, _, _ := procSHDoDragDrop.Call(
			hwnd,
			dataObj,
			0,
			dropEffectCopy|dropEffectLink,
			uintptr(unsafe.Pointer(&effect)),
		)
		if int32(hrDrop) < 0 {
			errCh <- fmt.Errorf("SHDoDragDrop failed (hr=0x%08x)", uint32(hrDrop))
			return
		}
		errCh <- nil
	}()

	return <-errCh
}
