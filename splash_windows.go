//go:build windows

package main

import (
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	gdi32                = syscall.NewLazyDLL("gdi32.dll")
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW = user32.NewProc("RegisterClassExW")
	procCreateWindowExW  = user32.NewProc("CreateWindowExW")
	procDefWindowProcW   = user32.NewProc("DefWindowProcW")
	procShowWindow       = user32.NewProc("ShowWindow")
	procUpdateWindow     = user32.NewProc("UpdateWindow")
	procGetMessageW      = user32.NewProc("GetMessageW")
	procTranslateMessage = user32.NewProc("TranslateMessage")
	procDispatchMessageW = user32.NewProc("DispatchMessageW")
	procPostMessageW     = user32.NewProc("PostMessageW")
	procPostQuitMessage  = user32.NewProc("PostQuitMessage")
	procDestroyWindow    = user32.NewProc("DestroyWindow")
	procGetSystemMetrics = user32.NewProc("GetSystemMetrics")
	procBeginPaint       = user32.NewProc("BeginPaint")
	procEndPaint         = user32.NewProc("EndPaint")
	procFillRect         = user32.NewProc("FillRect")
	procDrawTextW        = user32.NewProc("DrawTextW")
	procCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")
	procCreateFontW      = gdi32.NewProc("CreateFontW")
	procSelectObject     = gdi32.NewProc("SelectObject")
	procDeleteObject     = gdi32.NewProc("DeleteObject")
	procSetBkMode        = gdi32.NewProc("SetBkMode")
	procSetTextColor     = gdi32.NewProc("SetTextColor")
)

const (
	wsPopup       = 0x80000000
	wsVisible     = 0x10000000
	wsExTopmost   = 0x00000008
	wsExToolWin   = 0x00000080
	swShow        = 5
	wmDestroy     = 0x0002
	wmPaint       = 0x000F
	wmClose       = 0x0010
	smCxScreen    = 0
	smCyScreen    = 1
	transparent   = 1
	dtCenter      = 0x00000001
	dtSingleLine  = 0x00000020
	dtVCenter     = 0x00000004
	fwBold        = 700
	fwNormal      = 400
	defaultChar   = 1
	splashWidth   = 380
	splashHeight  = 170
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type rect struct {
	left, top, right, bottom int32
}

type paintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     rect
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
}

func rgb(r, g, b uint8) uintptr {
	return uintptr(r) | uintptr(g)<<8 | uintptr(b)<<16
}

func isSystemDark() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	defer k.Close()
	val, _, err := k.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		return true
	}
	return val == 0
}

type splashController struct {
	mu     sync.Mutex
	hwnd   uintptr
	closed bool
	done   chan struct{}
}

func showSplash() *splashController {
	sc := &splashController{
		done: make(chan struct{}),
	}

	dark := isSystemDark()
	bgColor := rgb(15, 18, 24)
	borderColor := rgb(42, 51, 68)
	titleColor := rgb(230, 237, 247)
	subColor := rgb(139, 152, 174)
	accentColor := rgb(59, 130, 246)
	if !dark {
		bgColor = rgb(255, 255, 255)
		borderColor = rgb(208, 215, 226)
		titleColor = rgb(22, 32, 46)
		subColor = rgb(90, 103, 122)
		accentColor = rgb(37, 99, 235)
	}

	titlePtr, _ := syscall.UTF16PtrFromString("Focus Stack GUI")
	subPtr, _ := syscall.UTF16PtrFromString("Starting up…")
	classPtr, _ := syscall.UTF16PtrFromString("FocusStackSplashClass")
	fontPtr, _ := syscall.UTF16PtrFromString("Segoe UI")

	ready := make(chan struct{})

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(sc.done)

		wndProc := syscall.NewCallback(func(hwnd uintptr, uMsg uint32, wParam, lParam uintptr) uintptr {
			switch uMsg {
			case wmPaint:
				var ps paintStruct
				hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))

				// Outer border
				borderBrush, _, _ := procCreateSolidBrush.Call(borderColor)
				outer := rect{0, 0, splashWidth, splashHeight}
				procFillRect.Call(hdc, uintptr(unsafe.Pointer(&outer)), borderBrush)
				procDeleteObject.Call(borderBrush)

				// Inner background
				bgBrush, _, _ := procCreateSolidBrush.Call(bgColor)
				inner := rect{1, 1, splashWidth - 1, splashHeight - 1}
				procFillRect.Call(hdc, uintptr(unsafe.Pointer(&inner)), bgBrush)
				procDeleteObject.Call(bgBrush)

				// Top accent bar
				accentBrush, _, _ := procCreateSolidBrush.Call(accentColor)
				bar := rect{1, 1, splashWidth - 1, 5}
				procFillRect.Call(hdc, uintptr(unsafe.Pointer(&bar)), accentBrush)
				procDeleteObject.Call(accentBrush)

				procSetBkMode.Call(hdc, transparent)

				// Title text
				titleH := int32(-26)
				titleFont, _, _ := procCreateFontW.Call(
					uintptr(titleH), 0, 0, 0, fwBold, 0, 0, 0,
					defaultChar, 0, 0, 0, 0, uintptr(unsafe.Pointer(fontPtr)),
				)
				oldFont, _, _ := procSelectObject.Call(hdc, titleFont)
				procSetTextColor.Call(hdc, titleColor)
				titleRect := rect{20, 44, splashWidth - 20, 88}
				procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(titlePtr)), ^uintptr(0), uintptr(unsafe.Pointer(&titleRect)), dtCenter|dtVCenter|dtSingleLine)
				procSelectObject.Call(hdc, oldFont)
				procDeleteObject.Call(titleFont)

				// Subtitle text
				subH := int32(-15)
				subFont, _, _ := procCreateFontW.Call(
					uintptr(subH), 0, 0, 0, fwNormal, 0, 0, 0,
					defaultChar, 0, 0, 0, 0, uintptr(unsafe.Pointer(fontPtr)),
				)
				oldFont, _, _ = procSelectObject.Call(hdc, subFont)
				procSetTextColor.Call(hdc, subColor)
				subRect := rect{20, 92, splashWidth - 20, 126}
				procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(subPtr)), ^uintptr(0), uintptr(unsafe.Pointer(&subRect)), dtCenter|dtVCenter|dtSingleLine)
				procSelectObject.Call(hdc, oldFont)
				procDeleteObject.Call(subFont)

				procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
				return 0
			case wmClose:
				procDestroyWindow.Call(hwnd)
				return 0
			case wmDestroy:
				procPostQuitMessage.Call(0)
				return 0
			}
			ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(uMsg), wParam, lParam)
			return ret
		})

		hInst, _, _ := procGetModuleHandleW.Call(0)
		wc := wndClassExW{
			cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			lpfnWndProc:   wndProc,
			hInstance:     hInst,
			lpszClassName: classPtr,
		}
		procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

		cx, _, _ := procGetSystemMetrics.Call(smCxScreen)
		cy, _, _ := procGetSystemMetrics.Call(smCyScreen)
		x := (int32(cx) - splashWidth) / 2
		y := (int32(cy) - splashHeight) / 2

		hwnd, _, _ := procCreateWindowExW.Call(
			wsExTopmost|wsExToolWin,
			uintptr(unsafe.Pointer(classPtr)),
			uintptr(unsafe.Pointer(titlePtr)),
			wsPopup|wsVisible,
			uintptr(x), uintptr(y),
			splashWidth, splashHeight,
			0, 0, hInst, 0,
		)

		sc.mu.Lock()
		if sc.closed {
			sc.mu.Unlock()
			if hwnd != 0 {
				procDestroyWindow.Call(hwnd)
			}
			close(ready)
			return
		}
		sc.hwnd = hwnd
		sc.mu.Unlock()

		procShowWindow.Call(hwnd, swShow)
		procUpdateWindow.Call(hwnd)
		close(ready)

		var m msg
		for {
			ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(ret) <= 0 {
				break
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()

	// Wait briefly until splash window is created so it's visible immediately.
	select {
	case <-ready:
	case <-time.After(300 * time.Millisecond):
	}

	// Safety auto-close after 20 seconds so it can never get stuck.
	go func() {
		time.Sleep(20 * time.Second)
		sc.Close()
	}()

	return sc
}

func (sc *splashController) Close() {
	if sc == nil {
		return
	}
	sc.mu.Lock()
	if sc.closed {
		sc.mu.Unlock()
		return
	}
	sc.closed = true
	hwnd := sc.hwnd
	sc.mu.Unlock()

	if hwnd != 0 {
		procPostMessageW.Call(hwnd, wmClose, 0, 0)
	}
}
