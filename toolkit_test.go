package maa

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/MaaXYZ/maa-framework-go/v4/controller/adb"
	"github.com/MaaXYZ/maa-framework-go/v4/controller/browser"
	"github.com/MaaXYZ/maa-framework-go/v4/controller/harmonyos"
	"github.com/MaaXYZ/maa-framework-go/v4/controller/ios"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/buffer"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

func TestToolkit_ConfigInitOptionFailure(t *testing.T) {
	var gotUserPath, gotDefaultJSON string
	called := false
	replaceNativeForTest(t, &native.MaaToolkitConfigInitOption, func(userPath, defaultJson string) bool {
		called = true
		gotUserPath, gotDefaultJSON = userPath, defaultJson
		return false
	})

	err := ConfigInitOption("my-path", `{"logging":false}`)
	require.Error(t, err)
	require.True(t, called)
	require.Equal(t, "my-path", gotUserPath)
	require.Equal(t, `{"logging":false}`, gotDefaultJSON)
}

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

func iosDiscoveryCancellationCount() int {
	iosDiscoveryCancellations.RLock()
	defer iosDiscoveryCancellations.RUnlock()
	return len(iosDiscoveryCancellations.entries)
}

func stubIOSDiscovery(t *testing.T) *atomic.Int64 {
	t.Helper()
	var destroyed atomic.Int64
	replaceNativeForTest(t, &native.MaaToolkitIOSDeviceListCreate, func() uintptr { return 42 })
	replaceNativeForTest(t, &native.MaaToolkitIOSDeviceListDestroy, func(uintptr) { destroyed.Add(1) })
	replaceNativeForTest(t, &native.MaaToolkitIOSDeviceFind, func(uintptr) bool { return true })
	replaceNativeForTest(t, &native.MaaToolkitIOSDeviceFindWithOptions, func(int32, string, native.MaaToolkitIOSDeviceCancelCallbackPtr, uintptr, uintptr) bool { return true })
	replaceNativeForTest(t, &native.MaaToolkitIOSDeviceListSize, func(uintptr) uint64 { return 0 })
	replaceNativeForTest(t, &native.MaaToolkitIOSDeviceListGetWarnings, func(uintptr) string { return `["partial discovery"]` })
	return &destroyed
}

func TestToolkit_IOSDiscoverySnapshot(t *testing.T) {
	destroyed := stubIOSDiscovery(t)
	replaceNativeForTest(t, &native.MaaToolkitIOSDeviceFindWithOptions, func(int32, string, native.MaaToolkitIOSDeviceCancelCallbackPtr, uintptr, uintptr) bool {
		t.Error("default discovery must use MaaToolkitIOSDeviceFind")
		return false
	})
	replaceNativeForTest(t, &native.MaaToolkitIOSDeviceListSize, func(uintptr) uint64 { return 1 })
	replaceNativeForTest(t, &native.MaaToolkitIOSDeviceListAt, func(list uintptr, index uint64) uintptr {
		require.Equal(t, uintptr(42), list)
		require.Zero(t, index)
		return 43
	})
	connections := `[{"transport":"usb","paired":true},{"transport":"wifi","address":"192.0.2.1","port":49152,"interface":"en0","extra":"preserved"}]`
	replaceNativeForTest(t, &native.MaaToolkitIOSDeviceGetName, func(device uintptr) string {
		require.Zero(t, destroyed.Load(), "fields must be copied before list destruction")
		require.Equal(t, uintptr(43), device)
		return "设备"
	})
	replaceNativeForTest(t, &native.MaaToolkitIOSDeviceGetUdid, func(uintptr) string { return "device-udid" })
	replaceNativeForTest(t, &native.MaaToolkitIOSDeviceGetState, func(uintptr) string { return "paired" })
	replaceNativeForTest(t, &native.MaaToolkitIOSDeviceGetConnections, func(uintptr) string { return connections })
	replaceNativeForTest(t, &native.MaaToolkitIOSDeviceGetScreencapMethods, func(uintptr) uint64 { return ^uint64(0) })
	before := liveNativeObjects.Load()
	result, err := FindIOSDevices()
	require.NoError(t, err)
	require.Equal(t, `["partial discovery"]`, result.Warnings)
	require.Equal(t, []*IOSDevice{{Name: "设备", UDID: "device-udid", State: "paired", Connections: connections, ScreencapMethod: ios.ScreencapAll}}, result.Devices)
	require.EqualValues(t, 1, destroyed.Load())
	require.Equal(t, before, liveNativeObjects.Load())
}

func TestToolkit_IOSDiscoveryNullableCallback(t *testing.T) {
	destroyed := stubIOSDiscovery(t)
	replaceNativeForTest(t, &native.MaaToolkitIOSDeviceFindWithOptions, func(connection int32, options string, callback native.MaaToolkitIOSDeviceCancelCallbackPtr, userdata, list uintptr) bool {
		require.Equal(t, int32(ios.ConnectionWiFi), connection)
		require.Equal(t, `{"timeout_ms":0,"server_port":17424}`, options)
		require.Zero(t, callback)
		require.Zero(t, userdata)
		require.Equal(t, uintptr(42), list)
		return true
	})
	result, err := FindIOSDevicesWithOptions(ios.ConnectionWiFi, `{"timeout_ms":0,"server_port":17424}`, nil)
	require.NoError(t, err)
	require.NotNil(t, result.Devices)
	require.Empty(t, result.Devices)
	require.EqualValues(t, 1, destroyed.Load())
}

func TestToolkit_IOSDiscoveryFailuresKeepWarningsAndRelease(t *testing.T) {
	for _, failure := range []string{"allocation", "discovery", "malformed options", "missing device", "callback panic"} {
		t.Run(failure, func(t *testing.T) {
			destroyed := stubIOSDiscovery(t)
			beforeObjects, beforeCallbacks := liveNativeObjects.Load(), iosDiscoveryCancellationCount()
			options := "{}"
			var cancelled func() bool
			switch failure {
			case "allocation":
				replaceNativeForTest(t, &native.MaaToolkitIOSDeviceListCreate, func() uintptr { return 0 })
			case "discovery", "malformed options":
				if failure == "malformed options" {
					options = "{"
				}
				replaceNativeForTest(t, &native.MaaToolkitIOSDeviceFindWithOptions, func(_ int32, got string, _ native.MaaToolkitIOSDeviceCancelCallbackPtr, _, _ uintptr) bool {
					require.Equal(t, options, got)
					return false
				})
			case "missing device":
				replaceNativeForTest(t, &native.MaaToolkitIOSDeviceListSize, func(uintptr) uint64 { return 1 })
				replaceNativeForTest(t, &native.MaaToolkitIOSDeviceListAt, func(uintptr, uint64) uintptr { return 0 })
			case "callback panic":
				cancelled = func() bool { panic("callback failed") }
				replaceNativeForTest(t, &native.MaaToolkitIOSDeviceFindWithOptions, func(_ int32, _ string, _ native.MaaToolkitIOSDeviceCancelCallbackPtr, token, _ uintptr) bool {
					result := make(chan uintptr, 1)
					go func() { result <- _MaaToolkitIOSDeviceCancelCallbackAgent(token) }()
					require.Equal(t, uintptr(1), <-result)
					return false
				})
			}
			result, err := FindIOSDevicesWithOptions(ios.ConnectionAuto, options, cancelled)
			require.Error(t, err)
			if failure == "allocation" {
				require.Nil(t, result)
				require.Zero(t, destroyed.Load())
			} else {
				require.Equal(t, `["partial discovery"]`, result.Warnings)
				require.ErrorContains(t, err, result.Warnings)
				require.EqualValues(t, 1, destroyed.Load())
			}
			if failure == "callback panic" {
				require.ErrorContains(t, err, "callback failed")
			}
			require.Equal(t, beforeObjects, liveNativeObjects.Load())
			require.Equal(t, beforeCallbacks, iosDiscoveryCancellationCount())
		})
	}
}

func TestToolkit_IOSDiscoveryCancellationLifecycle(t *testing.T) {
	destroyed := stubIOSDiscovery(t)
	beforeObjects, beforeCallbacks := liveNativeObjects.Load(), iosDiscoveryCancellationCount()
	var calls atomic.Int64
	var mu sync.Mutex
	tokens := make(map[uintptr]bool)
	replaceNativeForTest(t, &native.MaaToolkitIOSDeviceFindWithOptions, func(_ int32, _ string, callback native.MaaToolkitIOSDeviceCancelCallbackPtr, token, _ uintptr) bool {
		if uintptr(callback) != iosDeviceCancelCallback || token == 0 {
			t.Error("discovery must use the fixed callback and a nonzero integer token")
		}
		mu.Lock()
		if tokens[token] {
			t.Error("discovery reused a callback token")
		}
		tokens[token] = true
		mu.Unlock()
		worker := make(chan uintptr, 1)
		go func() { worker <- _MaaToolkitIOSDeviceCancelCallbackAgent(token) }()
		return <-worker == 0
	})
	cancelled := func() bool { calls.Add(1); return false }
	for range 64 {
		_, err := FindIOSDevicesWithOptions(ios.ConnectionAuto, "", cancelled)
		require.NoError(t, err)
	}
	var workers sync.WaitGroup
	for range 16 {
		workers.Go(func() {
			_, err := FindIOSDevicesWithOptions(ios.ConnectionAuto, "", cancelled)
			if err != nil {
				t.Errorf("concurrent discovery: %v", err)
			}
		})
	}
	workers.Wait()
	require.EqualValues(t, 80, calls.Load())
	require.EqualValues(t, 80, destroyed.Load())
	require.Len(t, tokens, 80)
	for token := range tokens {
		require.Equal(t, uintptr(1), _MaaToolkitIOSDeviceCancelCallbackAgent(token), "released tokens must not invoke user callbacks")
	}
	require.EqualValues(t, 80, calls.Load())
	require.Equal(t, beforeCallbacks, iosDiscoveryCancellationCount())
	require.Equal(t, beforeObjects, liveNativeObjects.Load())
}

func TestToolkit_IOSDiscoveryNativeCancellation(t *testing.T) {
	before := iosDiscoveryCancellationCount()
	var calls atomic.Int64
	result, err := FindIOSDevicesWithOptions(ios.ConnectionAuto, "{}", func() bool { calls.Add(1); return true })
	require.Error(t, err)
	require.NotNil(t, result)
	require.Contains(t, result.Warnings, "cancelled")
	require.Positive(t, calls.Load(), "the real native function must invoke the cancellation trampoline")
	require.Equal(t, before, iosDiscoveryCancellationCount())
}

func TestToolkit_IOSDiscoveryNativeInvalidOptions(t *testing.T) {
	result, err := FindIOSDevicesWithOptions(ios.ConnectionAuto, "{", nil)
	require.Error(t, err)
	require.NotNil(t, result)
	require.Contains(t, result.Warnings, "Invalid iOS discovery options")
}

func TestBrowserPageSnapshot(t *testing.T) {
	replaceNativeForTest(t, &native.MaaToolkitBrowserPageFindAll, func(c *native.MaaBrowserConnection, list uintptr) bool {
		require.Equal(t, int32(browser.ConnectionEndpoint), c.Mode)
		require.NotNil(t, c.Endpoint)
		require.Nil(t, c.UserDataDir)
		return true
	})
	replaceNativeForTest(t, &native.MaaToolkitBrowserPageListSize, func(uintptr) uint64 { return 1 })
	replaceNativeForTest(t, &native.MaaToolkitBrowserPageListAt, func(uintptr, uint64) uintptr { return 42 })
	replaceNativeForTest(t, &native.MaaToolkitBrowserPageGetTargetId, func(uintptr) string { return "tab" })
	replaceNativeForTest(t, &native.MaaToolkitBrowserPageGetTitle, func(uintptr) string { return "Title" })
	replaceNativeForTest(t, &native.MaaToolkitBrowserPageGetUrl, func(uintptr) string { return "http://localhost/" })
	pages, err := FindBrowserPages(browser.Connection{Mode: browser.ConnectionEndpoint, Endpoint: "http://localhost:9222"})
	require.NoError(t, err)
	require.Equal(t, []*BrowserPage{{TargetID: "tab", Title: "Title", URL: "http://localhost/"}}, pages)
}

func TestToolkit_FindDesktopWindowsStub(t *testing.T) {
	const listHandle = uintptr(9)
	var fakeHandle int

	replaceNativeForTest(t, &native.MaaToolkitDesktopWindowListCreate, func() uintptr { return listHandle })
	replaceNativeForTest(t, &native.MaaToolkitDesktopWindowListDestroy, func(handle uintptr) {
		require.Equal(t, listHandle, handle)
	})
	replaceNativeForTest(t, &native.MaaToolkitDesktopWindowGetHandle, func(uintptr) unsafe.Pointer {
		return unsafe.Pointer(&fakeHandle)
	})
	replaceNativeForTest(t, &native.MaaToolkitDesktopWindowGetClassName, func(uintptr) string { return "WindowClass" })
	replaceNativeForTest(t, &native.MaaToolkitDesktopWindowGetWindowName, func(uintptr) string { return "Window Title" })

	t.Run("field mapping", func(t *testing.T) {
		replaceNativeForTest(t, &native.MaaToolkitDesktopWindowFindAll, func(buffer uintptr) bool {
			require.Equal(t, listHandle, buffer)
			return true
		})
		replaceNativeForTest(t, &native.MaaToolkitDesktopWindowListSize, func(uintptr) uint64 { return 1 })
		replaceNativeForTest(t, &native.MaaToolkitDesktopWindowListAt, func(_ uintptr, index uint64) uintptr {
			require.Equal(t, uint64(0), index)
			return 77
		})

		windows, err := FindDesktopWindows()
		require.NoError(t, err)
		require.Equal(t, []*DesktopWindow{{
			Handle:     unsafe.Pointer(&fakeHandle),
			ClassName:  "WindowClass",
			WindowName: "Window Title",
		}}, windows)
	})

	t.Run("empty result is an empty slice", func(t *testing.T) {
		replaceNativeForTest(t, &native.MaaToolkitDesktopWindowFindAll, func(uintptr) bool { return true })
		replaceNativeForTest(t, &native.MaaToolkitDesktopWindowListSize, func(uintptr) uint64 { return 0 })

		windows, err := FindDesktopWindows()
		require.NoError(t, err)
		require.NotNil(t, windows)
		require.Empty(t, windows)
	})

	t.Run("native failure surfaces an error", func(t *testing.T) {
		replaceNativeForTest(t, &native.MaaToolkitDesktopWindowFindAll, func(uintptr) bool { return false })

		windows, err := FindDesktopWindows()
		require.Error(t, err)
		require.Nil(t, windows)
	})
}

func TestToolkit_FindGamescopeInstances(t *testing.T) {
	destroyed := 0
	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceListCreate, func() uintptr { return 1 })
	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceListDestroy, func(handle uintptr) {
		require.Equal(t, uintptr(1), handle)
		destroyed++
	})
	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceFindAll, func(buffer uintptr) bool { return buffer == 1 })
	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceListSize, func(list uintptr) uint64 { return 2 })
	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceListAt, func(list uintptr, index uint64) uintptr { return uintptr(index + 10) })
	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceGetDisplayNo, func(instance uintptr) uint32 { return uint32(instance - 10) })
	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceGetPipeWireNodeId, func(instance uintptr) uint32 { return uint32(instance + 100) })
	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceGetEisSocketPath, func(instance uintptr) string { return "socket" })

	instances, err := FindGamescopeInstances()
	require.NoError(t, err)
	require.Equal(t, []*GamescopeInstance{
		{DisplayNo: 0, PipeWireNodeID: 110, EisSocketPath: "socket"},
		{DisplayNo: 1, PipeWireNodeID: 111, EisSocketPath: "socket"},
	}, instances)
	require.Equal(t, 1, destroyed)

	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceListSize, func(uintptr) uint64 { return 0 })
	instances, err = FindGamescopeInstances()
	require.NoError(t, err)
	require.NotNil(t, instances)
	require.Empty(t, instances)
	require.Equal(t, 2, destroyed)

	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceListSize, func(uintptr) uint64 { return 2 })
	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceFindAll, func(uintptr) bool { return false })
	instances, err = FindGamescopeInstances()
	require.Error(t, err)
	require.Nil(t, instances)
	require.Equal(t, 3, destroyed)
}

func TestToolkit_MacOSPermissionWrappers(t *testing.T) {
	var checked, requested, revealed []MacOSPermission
	replaceNativeForTest(t, &native.MaaToolkitMacOSCheckPermission, func(perm native.MaaMacOSPermission) bool {
		checked = append(checked, MacOSPermission(perm))
		return perm == native.MaaMacOSPermissionScreenCapture
	})
	replaceNativeForTest(t, &native.MaaToolkitMacOSRequestPermission, func(perm native.MaaMacOSPermission) bool {
		requested = append(requested, MacOSPermission(perm))
		return false
	})
	replaceNativeForTest(t, &native.MaaToolkitMacOSRevealPermissionSettings, func(perm native.MaaMacOSPermission) bool {
		revealed = append(revealed, MacOSPermission(perm))
		return true
	})

	require.True(t, MacOSCheckPermission(MacOSPermissionScreenCapture))
	require.False(t, MacOSCheckPermission(MacOSPermissionAccessibility))
	require.False(t, MacOSRequestPermission(MacOSPermissionAccessibility))
	require.True(t, MacOSRevealPermissionSettings(MacOSPermission(99)))

	require.Equal(t, []MacOSPermission{MacOSPermissionScreenCapture, MacOSPermissionAccessibility}, checked)
	require.Equal(t, []MacOSPermission{MacOSPermissionAccessibility}, requested)
	require.Equal(t, []MacOSPermission{MacOSPermission(99)}, revealed)
}

func TestStartWin32ChildSessionProvider_UnsupportedPlatform(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("starting a real Windows child session may require sign-in")
	}
	session, descriptor, err := StartWin32ChildSessionProvider()
	require.Error(t, err)
	require.Nil(t, session)
	require.Empty(t, descriptor)
}

func TestStartWin32ChildSessionProvider_OwnedLifecycle(t *testing.T) {
	const handle = uintptr(0x123456)
	const descriptor = `{"endpoint":"tcp://127.0.0.1:2345","token":"test-token"}`
	replaceNativeForTest(t, &native.MaaToolkitWin32ChildSessionStartProvider, func(out uintptr) uintptr {
		require.True(t, buffer.NewStringBufferByHandle(out).Set(descriptor))
		return handle
	})
	destroyed := 0
	replaceNativeForTest(t, &native.MaaToolkitWin32ChildSessionDestroy, func(got uintptr) {
		require.Equal(t, handle, got)
		destroyed++
	})
	before := liveNativeObjects.Load()
	session, got, err := StartWin32ChildSessionProvider()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, session.Destroy()) })
	require.Equal(t, descriptor, got)
	require.Equal(t, before+1, liveNativeObjects.Load())
	require.NoError(t, session.Destroy())
	require.NoError(t, session.Destroy())
	require.Equal(t, 1, destroyed)
	require.Equal(t, before, liveNativeObjects.Load())
}

func TestStartWin32ChildSessionProvider_InvalidDescriptor(t *testing.T) {
	// A non-null handle from the native side guarantees a nonempty descriptor,
	// so the only reachable read-back failure is an embedded NUL.
	const descriptor = "descriptor\x00suffix"
	const handle = uintptr(0x123456)
	replaceNativeForTest(t, &native.MaaToolkitWin32ChildSessionStartProvider, func(out uintptr) uintptr {
		require.True(t, buffer.NewStringBufferByHandle(out).SetWithSize(descriptor, uint64(len(descriptor))))
		return handle
	})
	destroyed := 0
	replaceNativeForTest(t, &native.MaaToolkitWin32ChildSessionDestroy, func(got uintptr) {
		require.Equal(t, handle, got)
		destroyed++
	})
	before := liveNativeObjects.Load()
	session, got, err := StartWin32ChildSessionProvider()
	require.Error(t, err)
	require.Nil(t, session)
	require.Empty(t, got)
	require.Equal(t, 1, destroyed)
	require.Equal(t, before, liveNativeObjects.Load())
}

func TestToolkit_PortalHelperBoundary(t *testing.T) {
	var createCalls, destroyCalls, otherCalls atomic.Int64
	count := func() { otherCalls.Add(1) }

	// A fake create/destroy pair keeps the helper owned by the test while
	// every other native portal entry point is replaced by a call counter.
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperCreate, func() uintptr {
		createCalls.Add(1)
		return 42
	})
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperDestroy, func(uintptr) {
		destroyCalls.Add(1)
	})
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperOpenStream, func(uintptr) bool {
		count()
		return true
	})
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperGetPersist, func(uintptr) bool {
		count()
		return true
	})
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperSetPersist, func(uintptr, bool) {
		count()
	})
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperGetPipeWireFD, func(uintptr) int32 {
		count()
		return 17
	})
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperGetPipeWireNodeID, func(uintptr) uint32 {
		count()
		return 23
	})
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperGetRestoreToken, func(uintptr) string {
		count()
		return "token"
	})
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperSetRestoreToken, func(uintptr, string) {
		count()
	})

	before := liveNativeObjects.Load()
	helper, err := NewPortalHelper()
	require.NoError(t, err)
	require.NotNil(t, helper)
	require.EqualValues(t, 1, createCalls.Load())
	require.Equal(t, before+1, liveNativeObjects.Load())

	helper.Destroy()
	require.EqualValues(t, 1, destroyCalls.Load())
	require.Equal(t, before, liveNativeObjects.Load())

	for _, tc := range []struct {
		name   string
		helper *PortalHelper
	}{
		{name: "destroyed", helper: helper},
		{name: "nil"},
		{name: "zero value", helper: &PortalHelper{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Error(t, tc.helper.OpenStream())
			require.False(t, tc.helper.Persist())
			require.Equal(t, -1, tc.helper.PipeWireFD())
			require.Zero(t, tc.helper.PipeWireNodeID())
			require.Empty(t, tc.helper.RestoreToken())
			tc.helper.SetPersist(true)
			tc.helper.SetRestoreToken("restored-token")
			tc.helper.Destroy()
			require.Zero(t, otherCalls.Load(), "closed helpers must not reach native code")
			require.EqualValues(t, 1, destroyCalls.Load(), "Destroy after closure must not destroy again")
		})
	}

	require.Zero(t, otherCalls.Load(), "closed helpers must not reach native code")
	require.EqualValues(t, 1, createCalls.Load())
	require.EqualValues(t, 1, destroyCalls.Load())
	require.Equal(t, before, liveNativeObjects.Load())
}

func TestToolkit_PortalHelper(t *testing.T) {
	destroyed := 0
	persist := false
	token := ""
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperCreate, func() uintptr { return 42 })
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperDestroy, func(handle uintptr) {
		require.Equal(t, uintptr(42), handle)
		destroyed++
	})
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperOpenStream, func(handle uintptr) bool { return handle == 42 })
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperGetPersist, func(uintptr) bool { return persist })
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperSetPersist, func(_ uintptr, enable bool) { persist = enable })
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperGetPipeWireFD, func(uintptr) int32 { return 17 })
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperGetPipeWireNodeID, func(uintptr) uint32 { return 23 })
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperGetRestoreToken, func(uintptr) string { return token })
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperSetRestoreToken, func(_ uintptr, value string) { token = value })

	helper, err := NewPortalHelper()
	require.NoError(t, err)
	helper.SetPersist(true)
	require.True(t, helper.Persist())
	helper.SetRestoreToken("saved-token")
	require.Equal(t, "saved-token", helper.RestoreToken())
	require.NoError(t, helper.OpenStream())
	require.Equal(t, 17, helper.PipeWireFD())
	require.Equal(t, uint32(23), helper.PipeWireNodeID())
	helper.Destroy()
	helper.Destroy()
	require.Equal(t, 1, destroyed)
	require.Error(t, helper.OpenStream())

	replaceNativeForTest(t, &native.MaaToolkitPortalHelperCreate, func() uintptr { return 0 })
	helper, err = NewPortalHelper()
	require.Error(t, err)
	require.Nil(t, helper)
}

func TestToolkit_PortalHelperConcurrentDestroy(t *testing.T) {
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperCreate, func() uintptr { return 42 })
	entered := make(chan uintptr, 2)
	releaseDestroy := make(chan struct{})
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperDestroy, func(handle uintptr) {
		entered <- handle
		<-releaseDestroy
	})

	before := liveNativeObjects.Load()
	helper, err := NewPortalHelper()
	require.NoError(t, err)
	done := make(chan struct{}, 2)
	go func() {
		helper.Destroy()
		done <- struct{}{}
	}()
	require.Equal(t, uintptr(42), <-entered)

	secondStarted := make(chan struct{})
	go func() {
		close(secondStarted)
		helper.Destroy()
		done <- struct{}{}
	}()
	<-secondStarted
	select {
	case handle := <-entered:
		close(releaseDestroy)
		<-done
		<-done
		t.Fatalf("native destroy called twice for handle %d", handle)
	case <-time.After(25 * time.Millisecond):
	}
	close(releaseDestroy)
	<-done
	<-done
	require.Empty(t, entered)
	require.Equal(t, before, liveNativeObjects.Load())
}
