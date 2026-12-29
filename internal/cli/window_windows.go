//go:build windows

package cli

import (
	"errors"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Chromium ignores Esc for a browser-level fullscreen window started with
// --start-fullscreen ("Press F11 to exit full screen"), so the station sends the
// platform's own fullscreen key to its window instead. That keeps the OS taskbar
// hidden in fullscreen and gives the page a reliable Esc-to-windowed behaviour.

var (
	user32                       = windows.NewLazySystemDLL("user32.dll")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procShowWindow               = user32.NewProc("ShowWindow")
	procPostMessageW             = user32.NewProc("PostMessageW")
	procGetWindowRect            = user32.NewProc("GetWindowRect")
	procMonitorFromWindow        = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW          = user32.NewProc("GetMonitorInfoW")
	procKeybdEvent               = user32.NewProc("keybd_event")
	procMapVirtualKeyW           = user32.NewProc("MapVirtualKeyW")
)

type winRect struct {
	Left, Top, Right, Bottom int32
}

type winMonitorInfo struct {
	Size    uint32
	Monitor winRect
	Work    winRect
	Flags   uint32
}

var (
	enumWindowMu    sync.Mutex
	enumWindowPID   uint32
	enumWindowFound uintptr
	enumWindowCB    = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		var pid uint32
		procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid != enumWindowPID {
			return 1
		}
		if vis, _, _ := procIsWindowVisible.Call(hwnd); vis == 0 {
			return 1
		}
		enumWindowFound = hwnd
		return 0
	})
)

func findProcessWindow(pid int) uintptr {
	if pid <= 0 {
		return 0
	}
	// Fast path: when Esc is pressed the station window is already foreground.
	if fg, _, _ := procGetForegroundWindow.Call(); fg != 0 {
		var fgpid uint32
		procGetWindowThreadProcessId.Call(fg, uintptr(unsafe.Pointer(&fgpid)))
		if int(fgpid) == pid {
			return fg
		}
	}
	enumWindowMu.Lock()
	defer enumWindowMu.Unlock()
	enumWindowPID = uint32(pid)
	enumWindowFound = 0
	procEnumWindows.Call(enumWindowCB, 0)
	return enumWindowFound
}

func windowIsFullscreen(hwnd uintptr) bool {
	var rc winRect
	if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); ok == 0 {
		return false
	}
	mon, _, _ := procMonitorFromWindow.Call(hwnd, 2) // MONITOR_DEFAULTTONEAREST
	if mon == 0 {
		return false
	}
	mi := winMonitorInfo{Size: uint32(unsafe.Sizeof(winMonitorInfo{}))}
	if ok, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return false
	}
	return rc.Left <= mi.Monitor.Left && rc.Top <= mi.Monitor.Top &&
		rc.Right >= mi.Monitor.Right && rc.Bottom >= mi.Monitor.Bottom
}

func controlAppWindow(w *appWindow, action string) error {
	if w == nil || w.cmd == nil || w.cmd.Process == nil {
		return errors.New("no station window process")
	}
	hwnd := findProcessWindow(w.cmd.Process.Pid)
	if hwnd == 0 {
		return errors.New("station window is not open")
	}
	switch action {
	case "minimize":
		procShowWindow.Call(hwnd, 6) // SW_MINIMIZE
		return nil
	case "close":
		if ok, _, _ := procPostMessageW.Call(hwnd, 0x0010, 0, 0); ok == 0 { // WM_CLOSE
			return errors.New("could not close the station window")
		}
		return nil
	}
	return errors.New("unknown window action")
}

func setAppWindowFullscreen(w *appWindow, fullscreen bool) error {
	if w == nil || w.cmd == nil || w.cmd.Process == nil {
		return errors.New("no station window process")
	}
	hwnd := findProcessWindow(w.cmd.Process.Pid)
	if hwnd == 0 {
		return errors.New("station window is not open")
	}
	if windowIsFullscreen(hwnd) == fullscreen {
		return nil
	}
	procSetForegroundWindow.Call(hwnd)
	time.Sleep(40 * time.Millisecond)
	scan, _, _ := procMapVirtualKeyW.Call(0x7A, 0) // VK_F11
	procKeybdEvent.Call(0x7A, scan, 0, 0)
	time.Sleep(50 * time.Millisecond)
	procKeybdEvent.Call(0x7A, scan, 2, 0) // KEYEVENTF_KEYUP
	time.Sleep(150 * time.Millisecond)
	if windowIsFullscreen(hwnd) != fullscreen {
		return errors.New("browser did not switch window mode (press F11)")
	}
	return nil
}
