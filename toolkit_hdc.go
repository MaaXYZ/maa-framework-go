package maa

import (
	"errors"
	"strings"

	"github.com/MaaXYZ/maa-framework-go/v4/controller/harmonyos"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
)

// HarmonyOSDevice describes an online device and the HDC executable that found it.
type HarmonyOSDevice struct {
	Name            string
	HDCPath         string
	HDCSerial       string
	ScreencapMethod harmonyos.ScreencapMethod
	InputMethod     harmonyos.InputMethod
	Config          string
}

// FindHarmonyOSDevices searches for HDC or uses the first supplied executable.
// A successful query with no online devices returns an empty slice.
func FindHarmonyOSDevices(specifiedHDC ...string) ([]*HarmonyOSDevice, error) {
	if len(specifiedHDC) > 0 && (specifiedHDC[0] == "" || strings.IndexByte(specifiedHDC[0], 0) >= 0) {
		return nil, errors.New("HDC executable path must be nonempty and contain no NUL")
	}
	if err := acquireLibrary(); err != nil {
		return nil, err
	}
	defer lifecycleMu.RUnlock()
	list := native.MaaToolkitHarmonyOSDeviceListCreate()
	if list == 0 {
		return nil, errors.New("failed to allocate HarmonyOS device list")
	}
	defer native.MaaToolkitHarmonyOSDeviceListDestroy(list)
	var ok bool
	if len(specifiedHDC) > 0 {
		ok = native.MaaToolkitHarmonyOSDeviceFindSpecified(specifiedHDC[0], list)
	} else {
		ok = native.MaaToolkitHarmonyOSDeviceFind(list)
	}
	if !ok {
		return nil, errors.New("failed to find HarmonyOS devices")
	}
	devices := make([]*HarmonyOSDevice, native.MaaToolkitHarmonyOSDeviceListSize(list))
	for i := range devices {
		device := native.MaaToolkitHarmonyOSDeviceListAt(list, uint64(i))
		if device == 0 {
			return nil, errors.New("failed to read HarmonyOS device")
		}
		devices[i] = &HarmonyOSDevice{
			Name:            native.MaaToolkitHarmonyOSDeviceGetName(device),
			HDCPath:         native.MaaToolkitHarmonyOSDeviceGetHdcPath(device),
			HDCSerial:       native.MaaToolkitHarmonyOSDeviceGetHdcSerial(device),
			ScreencapMethod: harmonyos.ScreencapMethod(native.MaaToolkitHarmonyOSDeviceGetScreencapMethods(device)),
			InputMethod:     harmonyos.InputMethod(native.MaaToolkitHarmonyOSDeviceGetInputMethods(device)),
			Config:          native.MaaToolkitHarmonyOSDeviceGetConfig(device),
		}
	}
	return devices, nil
}
