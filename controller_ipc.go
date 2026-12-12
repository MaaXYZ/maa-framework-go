package maa

import (
	"errors"
	"strings"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
)

// NewIPCController creates an unconnected controller for a listening Provider.
// connection is its UTF-8 JSON descriptor containing a loopback TCP endpoint
// and a nonempty token. Call PostConnect to perform the handshake. Keep the
// descriptor out of logs and saved settings.
func NewIPCController(connection string) (*Controller, error) {
	if connection == "" || strings.IndexByte(connection, 0) >= 0 {
		return nil, errors.New("invalid IPC connection descriptor")
	}
	if err := acquireLibrary(); err != nil {
		return nil, err
	}
	defer lifecycleMu.RUnlock()
	handle := native.MaaIpcControllerCreate(connection)
	if handle == 0 {
		return nil, errors.New("failed to create IPC controller")
	}
	initControllerStore(handle)
	return newOwnedController(handle), nil
}
