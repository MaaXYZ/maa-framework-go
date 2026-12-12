package maa

import (
	"errors"
	"strings"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/buffer"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
)

// Win32ChildSession owns the RDP child desktop and its bundled Provider.
type Win32ChildSession struct{ state *handleState }

// StartWin32ChildSessionProvider opens the current user's RDP child desktop,
// starts the bundled Provider, and returns its credential-bearing connection
// descriptor for NewIPCController. This blocks and can prompt for Windows
// sign-in. For graphical applications, call it off the UI thread. On other
// platforms the call fails. Keep the descriptor out of logs and saved settings.
func StartWin32ChildSessionProvider() (*Win32ChildSession, string, error) {
	if err := acquireLibrary(); err != nil {
		return nil, "", err
	}
	defer lifecycleMu.RUnlock()
	connection := buffer.NewStringBuffer()
	if connection == nil {
		return nil, "", errors.New("failed to allocate connection buffer")
	}
	defer connection.Destroy()
	handle := native.MaaToolkitWin32ChildSessionStartProvider(connection.Handle())
	if handle == 0 {
		return nil, "", errors.New("failed to start Windows child session provider")
	}
	descriptor := connection.GetWithSize()
	// A non-null handle implies the provider published a nonempty descriptor,
	// so only the ABI read-back needs checking here.
	if strings.IndexByte(descriptor, 0) >= 0 {
		native.MaaToolkitWin32ChildSessionDestroy(handle)
		return nil, "", errors.New("Windows child session provider returned an invalid connection descriptor")
	}
	return &Win32ChildSession{state: newHandleState(handle, native.MaaToolkitWin32ChildSessionDestroy)}, descriptor, nil
}

// Destroy stops the Provider and disconnects the child desktop without closing
// applications in it. Destroy the bound tasker and IPC controller first.
// Repeated calls are safe.
func (s *Win32ChildSession) Destroy() error {
	if s == nil {
		return nil
	}
	return s.state.close()
}
