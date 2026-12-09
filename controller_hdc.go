package maa

import (
	"errors"
	"strings"

	"github.com/MaaXYZ/maa-framework-go/v4/controller/harmonyos"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
)

// NewHarmonyOSController creates an unconnected, host-side HDC controller.
// Supply an HDC executable on the host and call PostConnect before use. An
// empty serial requires exactly one attached device. config must be a JSON
// object and defaults to "{}" when empty. config and agentPath are reserved.
// Independent touch down/move/up and key down/up are not supported.
func NewHarmonyOSController(hdcPath, serial string, screencap harmonyos.ScreencapMethod, input harmonyos.InputMethod, config, agentPath string) (*Controller, error) {
	if hdcPath == "" || strings.IndexByte(hdcPath, 0) >= 0 {
		return nil, errors.New("HDC executable path must be nonempty and contain no NUL")
	}
	for _, arg := range []string{serial, config, agentPath} {
		if strings.IndexByte(arg, 0) >= 0 {
			return nil, errors.New("HarmonyOS controller arguments must contain no NUL")
		}
	}
	if config == "" {
		config = "{}"
	}
	if err := acquireLibrary(); err != nil {
		return nil, err
	}
	defer lifecycleMu.RUnlock()
	handle := native.MaaHarmonyOSControllerCreate(hdcPath, serial, uint64(screencap), uint64(input), config, agentPath)
	if handle == 0 {
		return nil, errors.New("failed to create HarmonyOS controller")
	}
	initControllerStore(handle)
	return newOwnedController(handle), nil
}
