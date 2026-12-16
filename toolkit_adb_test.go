package maa

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MaaXYZ/maa-framework-go/v4/controller/adb"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

const adbFixtureRecordEnv = "MAA_GO_ADB_FIXTURE_RECORD"
const adbFixtureSerial = "maa-fixture-serial"

type adbFixtureCall struct {
	Args  []string `json:"args"`
	Error string   `json:"error,omitempty"`
}

func setupAdbFixture(t *testing.T) (adbPath, recordPath string) {
	t.Helper()
	adbPath, err := os.Executable()
	require.NoError(t, err)
	adbPath = filepath.ToSlash(adbPath)
	recordPath = filepath.Join(t.TempDir(), "adb-calls.jsonl")
	t.Setenv(adbFixtureRecordEnv, recordPath)
	return adbPath, recordPath
}

func runAdbFixture(recordPath string, args []string) int {
	output, monitor, err := adbFixtureResponse(args)
	call := adbFixtureCall{Args: args}
	if err != nil {
		call.Error = err.Error()
	}
	record, recordErr := json.Marshal(call)
	if recordErr != nil {
		return 2
	}
	file, recordErr := os.OpenFile(recordPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if recordErr != nil {
		return 2
	}
	_, recordErr = file.Write(append(record, '\n'))
	closeErr := file.Close()
	if err != nil || recordErr != nil || closeErr != nil {
		return 2
	}
	if monitor {
		// Native discovery owns this foreground monitor and terminates it when
		// destroying its temporary controller. No daemon or descendant is started.
		_, err = io.Copy(io.Discard, os.Stdin)
	} else {
		_, err = fmt.Fprint(os.Stdout, output)
	}
	if err != nil {
		return 2
	}
	return 0
}

func adbFixtureResponse(args []string) (output string, monitor bool, err error) {
	if len(args) == 1 && args[0] == "devices" {
		return "List of devices attached\n" + adbFixtureSerial + "\tdevice\noffline-serial\toffline\n", false, nil
	}
	if len(args) < 3 || args[0] != "-s" || args[1] != adbFixtureSerial {
		return "", false, fmt.Errorf("unexpected adb arguments: %q", args)
	}
	if len(args) == 3 && args[2] == "get-state" {
		return "device\n", false, nil
	}
	if len(args) == 4 && args[2] == "shell" {
		switch command := args[3]; {
		case command == "cat":
			return "", true, nil
		case command == "getprop sys.tencent.imei":
			return "\n", false, nil
		case strings.HasPrefix(command, "getprop "):
			return "fixture\n", false, nil
		}
	}
	return "", false, fmt.Errorf("unexpected adb arguments: %q", args)
}

func assertAdbFixtureCalls(t *testing.T, recordPath string) {
	t.Helper()
	data, err := os.ReadFile(recordPath)
	require.NoError(t, err)
	var calls [][]string
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var call adbFixtureCall
		require.NoError(t, json.Unmarshal([]byte(line), &call))
		require.Empty(t, call.Error)
		calls = append(calls, call.Args)
	}
	require.Contains(t, calls, []string{"devices"})
	require.Contains(t, calls, []string{"-s", adbFixtureSerial, "get-state"})
	require.Contains(t, calls, []string{"-s", adbFixtureSerial, "shell", "cat"})
}

func TestToolkit_FindAdbDevicesStub(t *testing.T) {
	const listHandle = uintptr(7)

	replaceNativeForTest(t, &native.MaaToolkitAdbDeviceListSize, func(list uintptr) uint64 {
		require.Equal(t, listHandle, list)
		return 1
	})
	replaceNativeForTest(t, &native.MaaToolkitAdbDeviceListAt, func(list uintptr, index uint64) uintptr {
		require.Equal(t, listHandle, list)
		require.Equal(t, uint64(0), index)
		return 100
	})
	replaceNativeForTest(t, &native.MaaToolkitAdbDeviceGetName, func(uintptr) string { return "serial-emulator" })
	replaceNativeForTest(t, &native.MaaToolkitAdbDeviceGetAdbPath, func(uintptr) string { return "/usr/bin/adb" })
	replaceNativeForTest(t, &native.MaaToolkitAdbDeviceGetAddress, func(uintptr) string { return "127.0.0.1:5555" })
	replaceNativeForTest(t, &native.MaaToolkitAdbDeviceGetScreencapMethods, func(uintptr) uint64 { return 3 })
	replaceNativeForTest(t, &native.MaaToolkitAdbDeviceGetInputMethods, func(uintptr) uint64 { return 4 })
	replaceNativeForTest(t, &native.MaaToolkitAdbDeviceGetConfig, func(uintptr) string { return `{"extras":{}}` })

	wantDevice := []*AdbDevice{{
		Name:            "serial-emulator",
		AdbPath:         "/usr/bin/adb",
		Address:         "127.0.0.1:5555",
		ScreencapMethod: adb.ScreencapMethod(3),
		InputMethod:     adb.InputMethod(4),
		Config:          `{"extras":{}}`,
	}}

	// Each subtest installs its own destroy stub so it can run in isolation.
	destroyStub := func(t *testing.T) *int {
		destroyed := 0
		replaceNativeForTest(t, &native.MaaToolkitAdbDeviceListDestroy, func(handle uintptr) {
			require.Equal(t, listHandle, handle)
			destroyed++
		})
		return &destroyed
	}

	t.Run("auto discovery uses MaaToolkitAdbDeviceFind", func(t *testing.T) {
		destroyed := destroyStub(t)
		replaceNativeForTest(t, &native.MaaToolkitAdbDeviceListCreate, func() uintptr { return listHandle })
		replaceNativeForTest(t, &native.MaaToolkitAdbDeviceFind, func(buffer uintptr) bool {
			require.Equal(t, listHandle, buffer)
			return true
		})
		replaceNativeForTest(t, &native.MaaToolkitAdbDeviceFindSpecified, func(string, uintptr) bool {
			t.Error("FindSpecified must not be called without a specified adb path")
			return false
		})

		devices, err := FindAdbDevices()
		require.NoError(t, err)
		require.Equal(t, wantDevice, devices)
		require.Equal(t, 1, *destroyed)
	})

	t.Run("specified discovery forwards only the first adb path", func(t *testing.T) {
		destroyed := destroyStub(t)
		replaceNativeForTest(t, &native.MaaToolkitAdbDeviceListCreate, func() uintptr { return listHandle })
		replaceNativeForTest(t, &native.MaaToolkitAdbDeviceFind, func(uintptr) bool {
			t.Error("Find must not be called when a specified adb path is given")
			return false
		})
		var gotPath string
		replaceNativeForTest(t, &native.MaaToolkitAdbDeviceFindSpecified, func(adbPath string, buffer uintptr) bool {
			gotPath = adbPath
			require.Equal(t, listHandle, buffer)
			return true
		})

		devices, err := FindAdbDevices("first-adb", "second-adb")
		require.NoError(t, err)
		require.Equal(t, "first-adb", gotPath)
		require.Equal(t, wantDevice, devices)
		require.Equal(t, 1, *destroyed)
	})

	t.Run("empty result is an empty slice", func(t *testing.T) {
		destroyed := destroyStub(t)
		replaceNativeForTest(t, &native.MaaToolkitAdbDeviceListCreate, func() uintptr { return listHandle })
		replaceNativeForTest(t, &native.MaaToolkitAdbDeviceFind, func(uintptr) bool { return true })
		replaceNativeForTest(t, &native.MaaToolkitAdbDeviceListSize, func(uintptr) uint64 { return 0 })

		devices, err := FindAdbDevices()
		require.NoError(t, err)
		require.NotNil(t, devices)
		require.Empty(t, devices)
		require.Equal(t, 1, *destroyed)
	})

	t.Run("native failure surfaces an error", func(t *testing.T) {
		destroyed := destroyStub(t)
		replaceNativeForTest(t, &native.MaaToolkitAdbDeviceListCreate, func() uintptr { return listHandle })
		replaceNativeForTest(t, &native.MaaToolkitAdbDeviceFind, func(uintptr) bool { return false })

		devices, err := FindAdbDevices()
		require.Error(t, err)
		require.Nil(t, devices)
		require.Equal(t, 1, *destroyed)
	})
}

func TestToolkit_FindAdbDevices(t *testing.T) {
	// Use the real native finder with a controlled executable instead of
	// scanning the host and potentially starting its long-lived adb server.
	adbPath, recordPath := setupAdbFixture(t)
	adbDevices, err := FindAdbDevices(adbPath)
	require.NoError(t, err)
	require.Len(t, adbDevices, 1)
	device := adbDevices[0]
	require.Equal(t, adbFixtureSerial, device.Address)
	require.Equal(t, adbPath, device.AdbPath)
	require.Equal(t, adbFixtureSerial+"-"+adbPath, device.Name)
	require.Equal(t, adb.ScreencapDefault, device.ScreencapMethod)
	require.Equal(t, adb.InputDefault, device.InputMethod)
	require.JSONEq(t, "{}", device.Config)
	assertAdbFixtureCalls(t, recordPath)
}
