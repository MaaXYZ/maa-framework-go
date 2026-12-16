package maa

import (
	"errors"
	"unsafe"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
)

// DesktopWindow represents a single desktop window found on the system.
type DesktopWindow struct {
	// Handle is the platform window handle cast to unsafe.Pointer: a Win32
	// HWND, a macOS CGWindowID (an SCWindow windowID, not an NSWindow
	// pointer), or on Linux a Wayland display number. It is a handle
	// value, not a Go pointer, and must not be dereferenced.
	Handle unsafe.Pointer
	// ClassName is the Win32 window class name, the macOS bundle
	// identifier, or on Linux the Wayland socket path.
	ClassName string
	// WindowName is the window title on Win32 and macOS, or on Linux the
	// Wayland socket file name.
	WindowName string
}

// FindDesktopWindows finds desktop windows. An empty slice with a nil
// error means no windows were found.
func FindDesktopWindows() ([]*DesktopWindow, error) {
	listHandle := native.MaaToolkitDesktopWindowListCreate()
	defer native.MaaToolkitDesktopWindowListDestroy(listHandle)
	got := native.MaaToolkitDesktopWindowFindAll(listHandle)
	if !got {
		return nil, errors.New("failed to find desktop windows")
	}

	size := native.MaaToolkitDesktopWindowListSize(listHandle)
	list := make([]*DesktopWindow, size)
	for i := uint64(0); i < size; i++ {
		windowHandle := native.MaaToolkitDesktopWindowListAt(listHandle, i)
		handle := native.MaaToolkitDesktopWindowGetHandle(windowHandle)
		className := native.MaaToolkitDesktopWindowGetClassName(windowHandle)
		windowName := native.MaaToolkitDesktopWindowGetWindowName(windowHandle)
		list[i] = &DesktopWindow{
			Handle:     handle,
			ClassName:  className,
			WindowName: windowName,
		}
	}
	return list, nil
}
