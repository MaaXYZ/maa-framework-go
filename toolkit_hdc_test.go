package maa

import (
	"path/filepath"
	"testing"

	"github.com/MaaXYZ/maa-framework-go/v4/controller/harmonyos"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

func TestFindHarmonyOSDevices(t *testing.T) {
	for _, path := range []string{"", "hdc\x00other", filepath.Join(t.TempDir(), "missing-hdc")} {
		_, err := FindHarmonyOSDevices(path)
		require.Error(t, err)
	}
	replaceNativeForTest(t, &native.MaaToolkitHarmonyOSDeviceFind, func(uintptr) bool { return true })
	devices, err := FindHarmonyOSDevices()
	require.NoError(t, err)
	require.Empty(t, devices)
}

func TestHarmonyOSDeviceSnapshot(t *testing.T) {
	replaceNativeForTest(t, &native.MaaToolkitHarmonyOSDeviceFindSpecified, func(path string, list uintptr) bool {
		require.Equal(t, "/tools/hdc", path)
		return true
	})
	replaceNativeForTest(t, &native.MaaToolkitHarmonyOSDeviceListSize, func(uintptr) uint64 { return 1 })
	replaceNativeForTest(t, &native.MaaToolkitHarmonyOSDeviceListAt, func(uintptr, uint64) uintptr { return 42 })
	replaceNativeForTest(t, &native.MaaToolkitHarmonyOSDeviceGetName, func(uintptr) string { return "Tablet" })
	replaceNativeForTest(t, &native.MaaToolkitHarmonyOSDeviceGetHdcPath, func(uintptr) string { return "/sdk/hdc" })
	replaceNativeForTest(t, &native.MaaToolkitHarmonyOSDeviceGetHdcSerial, func(uintptr) string { return "serial-1" })
	replaceNativeForTest(t, &native.MaaToolkitHarmonyOSDeviceGetScreencapMethods, func(uintptr) uint64 { return 2 })
	replaceNativeForTest(t, &native.MaaToolkitHarmonyOSDeviceGetInputMethods, func(uintptr) uint64 { return 1 })
	replaceNativeForTest(t, &native.MaaToolkitHarmonyOSDeviceGetConfig, func(uintptr) string { return "{}" })

	devices, err := FindHarmonyOSDevices("/tools/hdc")
	require.NoError(t, err)
	require.Equal(t, []*HarmonyOSDevice{{
		Name: "Tablet", HDCPath: "/sdk/hdc", HDCSerial: "serial-1",
		ScreencapMethod: harmonyos.ScreencapScreenCap, InputMethod: harmonyos.InputHdcShell, Config: "{}",
	}}, devices)
}
