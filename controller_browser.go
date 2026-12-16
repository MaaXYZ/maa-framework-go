package maa

import (
	"errors"
	"fmt"
	"strings"

	"github.com/MaaXYZ/maa-framework-go/v4/controller/browser"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
)

func validBrowserConnectionMode(mode browser.ConnectionMode) bool {
	switch mode {
	case browser.ConnectionAttach, browser.ConnectionLaunch, browser.ConnectionEndpoint:
		return true
	}
	return false
}

func browserConnection(c browser.Connection) (*native.MaaBrowserConnection, error) {
	raw := &native.MaaBrowserConnection{Mode: int32(c.Mode), Headless: c.Headless, Width: c.Width, Height: c.Height}
	for _, field := range []struct {
		value string
		dest  **byte
	}{
		{c.UserDataDir, &raw.UserDataDir}, {c.Endpoint, &raw.Endpoint}, {c.URL, &raw.URL}, {c.Executable, &raw.Executable},
	} {
		if strings.IndexByte(field.value, 0) >= 0 {
			return nil, errors.New("browser fields must contain no NUL")
		}
		if field.value != "" {
			*field.dest = &[]byte(field.value + "\x00")[0]
		}
	}
	return raw, nil
}

// NewBrowserController creates an unconnected browser controller. Supply a target
// from FindBrowserPages for Attach or Endpoint. Launch takes an empty target ID,
// starts the browser on PostConnect and closes it on Destroy.
func NewBrowserController(targetID string, connection browser.Connection, input browser.InputMethod) (*Controller, error) {
	if !validBrowserConnectionMode(connection.Mode) {
		return nil, fmt.Errorf("invalid browser connection mode %d", connection.Mode)
	}
	switch input {
	case browser.InputMouse, browser.InputTouch:
	default:
		return nil, fmt.Errorf("invalid browser input method %d", input)
	}
	if strings.IndexByte(targetID, 0) >= 0 || (targetID == "") != (connection.Mode == browser.ConnectionLaunch) {
		return nil, errors.New("invalid browser target ID for connection mode")
	}
	raw, err := browserConnection(connection)
	if err != nil {
		return nil, err
	}
	if err := acquireLibrary(); err != nil {
		return nil, err
	}
	defer lifecycleMu.RUnlock()
	handle := native.MaaBrowserControllerCreate(targetID, raw, uint64(input))
	if handle == 0 {
		return nil, errors.New("failed to create browser controller")
	}
	initControllerStore(handle)
	return newOwnedController(handle), nil
}
