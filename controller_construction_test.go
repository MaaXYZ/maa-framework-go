package maa

import (
	"path/filepath"
	"testing"
	"unsafe"

	"github.com/MaaXYZ/maa-framework-go/v4/controller/adb"
	"github.com/MaaXYZ/maa-framework-go/v4/controller/harmonyos"
	"github.com/MaaXYZ/maa-framework-go/v4/controller/ios"
	"github.com/MaaXYZ/maa-framework-go/v4/controller/macos"
	"github.com/MaaXYZ/maa-framework-go/v4/controller/win32"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/store"
	"github.com/stretchr/testify/require"
)

func TestNewIOSController_ValidationAndNativeFailure(t *testing.T) {
	calls := 0
	replaceNativeForTest(t, &native.MaaIOSControllerCreate, func(udid string, methods uint64, connection int32, config string) uintptr {
		calls++
		require.Equal(t, "device-udid", udid)
		require.Equal(t, ^uint64(0), methods)
		require.Equal(t, int32(ios.ConnectionWiFi), connection)
		require.Equal(t, `{"wifi_address":"192.0.2.1"}`, config)
		return 0
	})
	for _, udid := range []string{"", "device\x00suffix"} {
		ctrl, err := NewIOSController(udid, ios.ScreencapDefault, ios.ConnectionAuto, "")
		require.Error(t, err)
		require.Nil(t, ctrl)
	}
	ctrl, err := NewIOSController("device-udid", ios.ScreencapDefault, ios.ConnectionAuto, "{}\x00ignored")
	require.Error(t, err)
	require.Nil(t, ctrl)
	require.Zero(t, calls)

	before := liveNativeObjects.Load()
	ctrl, err = NewIOSController("device-udid", ios.ScreencapDefault, ios.ConnectionWiFi, `{"wifi_address":"192.0.2.1"}`)
	require.Error(t, err)
	require.Nil(t, ctrl)
	require.Equal(t, 1, calls)
	require.Equal(t, before, liveNativeObjects.Load())
}

func TestNewIOSController_OwnedLifecycle(t *testing.T) {
	const handle = uintptr(0x7654321)
	destroyed := 0
	replaceNativeForTest(t, &native.MaaIOSControllerCreate, func(_ string, _ uint64, _ int32, config string) uintptr {
		require.Empty(t, config, "empty configuration must keep native defaults")
		return handle
	})
	replaceNativeForTest(t, &native.MaaControllerDestroy, func(got uintptr) {
		require.Equal(t, handle, got)
		destroyed++
	})
	before := liveNativeObjects.Load()
	ctrl, err := NewIOSController("device", ios.ScreencapScreenshotService, ios.ConnectionUSB, "")
	require.NoError(t, err)
	require.True(t, ctrl.owned)
	require.Equal(t, before+1, liveNativeObjects.Load())
	store.CtrlStore.Update(handle, func(value *store.CtrlStoreValue) { require.NotNil(t, value.SinkIDToEventCallbackID) })
	state, ok := controllerStates.Load(handle)
	require.True(t, ok)
	require.Same(t, ctrl.state, state)
	require.NoError(t, ctrl.Destroy())
	require.NoError(t, ctrl.Destroy())
	require.Equal(t, 1, destroyed)
	require.Equal(t, before, liveNativeObjects.Load())
	_, ok = controllerStates.Load(handle)
	require.False(t, ok)
}

func TestNewIOSController_RealNativeLifecycle(t *testing.T) {
	before := liveNativeObjects.Load()
	ctrl, err := NewIOSController("go-binding-test-device", ios.ScreencapScreenshotService, ios.ConnectionAuto, "{}")
	require.NoError(t, err)
	require.NotNil(t, ctrl)
	t.Cleanup(func() { require.NoError(t, ctrl.Destroy()) })
	require.False(t, ctrl.Connected(), "construction must not connect to a device")
	require.Equal(t, before+1, liveNativeObjects.Load())
	require.NoError(t, ctrl.Destroy())
	require.NoError(t, ctrl.Destroy())
	require.Equal(t, before, liveNativeObjects.Load())
}

const windowsIPCLaunchCommand = `"C:\Program Files\Example\Example.exe" --windowed`

func TestNewIPCController_Validation(t *testing.T) {
	// Only the arguments this wrapper validates are covered here; descriptor
	// shapes rejected by the native parser are exercised by
	// TestNewControllers_NativeCreateFailure. Errors must not echo the token.
	for _, descriptor := range []string{
		"",
		`{"endpoint":"tcp://127.0.0.1:1","token":"must-not-be-logged"}` + "\x00ignore",
	} {
		ctrl, err := NewIPCController(descriptor)
		require.Error(t, err)
		require.NotContains(t, err.Error(), "must-not-be-logged")
		require.Nil(t, ctrl)
	}
}

func TestNewIPCController_NativeLifecycle(t *testing.T) {
	var connectHandles []uintptr
	replaceNativeForTest(t, &native.MaaControllerPostConnection, func(handle uintptr) int64 {
		connectHandles = append(connectHandles, handle)
		return 0 // A failed submission never opens a socket.
	})
	before := liveNativeObjects.Load()
	ctrl, err := NewIPCController(`{"endpoint":"tcp://127.0.0.1:1","token":"must-not-be-logged"}`)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, ctrl.Destroy()) })
	require.Empty(t, connectHandles, "construction must not submit a connection job, even if submission would fail")
	require.Equal(t, before+1, liveNativeObjects.Load())
	require.False(t, ctrl.Connected())
	info, err := ctrl.GetInfo()
	require.NoError(t, err)
	require.NotContains(t, info, "must-not-be-logged")
	job, err := ctrl.PostConnect()
	require.Error(t, err)
	require.True(t, job.Wait().Failure())
	require.Equal(t, []uintptr{ctrl.handle}, connectHandles)
	require.NoError(t, ctrl.Destroy())
	require.NoError(t, ctrl.Destroy())
	require.Equal(t, before, liveNativeObjects.Load())
}

func TestIPCController_AppIntentFFIBoundary(t *testing.T) {
	// Posting on an unconnected IPC controller never reaches a Provider.
	ctrl, err := NewIPCController(`{"endpoint":"tcp://127.0.0.1:1","token":"test-token"}`)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, ctrl.Destroy()) })
	for _, tc := range []struct {
		name   string
		intent string
		post   func(string) (*Job, error)
		native *func(uintptr, string) int64
	}{
		{"start", windowsIPCLaunchCommand, ctrl.PostStartApp, &native.MaaControllerPostStartApp},
		{"stop", "Example.exe", ctrl.PostStopApp, &native.MaaControllerPostStopApp},
	} {
		t.Run(tc.name, func(t *testing.T) {
			postNative := *tc.native
			var submitted []string
			replaceNativeForTest(t, tc.native, func(handle uintptr, intent string) int64 {
				submitted = append(submitted, intent)
				return postNative(handle, intent)
			})
			job, err := tc.post(tc.intent + "\x00suffix")
			require.ErrorContains(t, err, "NUL")
			require.ErrorIs(t, job.Error(), err)
			require.Zero(t, job.ID())
			require.True(t, job.Wait().Failure())
			require.Empty(t, submitted)

			job, err = tc.post(tc.intent)
			require.NoError(t, err)
			require.True(t, job.Wait().Failure(), "the operation is submitted but the controller is not connected")
			require.Equal(t, []string{tc.intent}, submitted)
		})
	}
}

func TestNewMacOSController_GestureMethod(t *testing.T) {
	// The public constant must reach the native create call; the ABI value
	// itself is pinned by the macos.input constant family in api-check.
	var called bool
	replaceNativeForTest(t, &native.MaaMacOSControllerCreate, func(windowID uint32, screencap native.MaaMacOSScreencapMethod, input native.MaaMacOSInputMethod) uintptr {
		called = true
		require.Equal(t, uint32(42), windowID)
		require.Equal(t, native.MaaMacOSScreencapMethod_ScreenCaptureKit, screencap)
		require.Equal(t, native.MaaMacOSInputMethod_Gesture, input)
		return 0
	})

	ctrl, err := NewMacOSController(42, macos.ScreencapScreenCaptureKit, macos.InputGesture)
	require.True(t, called)
	require.Error(t, err)
	require.Nil(t, ctrl)
}

// TestNewControllers_NativeCreateFailure pins the constructor failure
// contract: when native creation returns a null handle, every constructor
// reports an error and returns a nil controller.
func TestNewControllers_NativeCreateFailure(t *testing.T) {
	t.Run("Adb", func(t *testing.T) {
		old := native.MaaAdbControllerCreate
		native.MaaAdbControllerCreate = func(string, string, uint64, uint64, string, string) uintptr { return 0 }
		defer func() { native.MaaAdbControllerCreate = old }()
		ctrl, err := NewAdbController("adb", "127.0.0.1:5555", adb.ScreencapDefault, adb.InputDefault, "{}", "")
		require.Error(t, err)
		require.Nil(t, ctrl)
	})

	t.Run("PlayCover", func(t *testing.T) {
		old := native.MaaPlayCoverControllerCreate
		native.MaaPlayCoverControllerCreate = func(string, string) uintptr { return 0 }
		defer func() { native.MaaPlayCoverControllerCreate = old }()
		ctrl, err := NewPlayCoverController("127.0.0.1:5555", "com.example.app")
		require.Error(t, err)
		require.Nil(t, ctrl)
	})

	t.Run("Win32", func(t *testing.T) {
		old := native.MaaWin32ControllerCreate
		native.MaaWin32ControllerCreate = func(unsafe.Pointer, uint64, uint64, uint64) uintptr { return 0 }
		defer func() { native.MaaWin32ControllerCreate = old }()
		ctrl, err := NewWin32Controller(nil, win32.ScreencapForeground, win32.InputSeize, win32.InputSeize)
		require.Error(t, err)
		require.Nil(t, ctrl)
	})

	t.Run("MacOS", func(t *testing.T) {
		old := native.MaaMacOSControllerCreate
		native.MaaMacOSControllerCreate = func(uint32, native.MaaMacOSScreencapMethod, native.MaaMacOSInputMethod) uintptr { return 0 }
		defer func() { native.MaaMacOSControllerCreate = old }()
		ctrl, err := NewMacOSController(0, macos.ScreencapScreenCaptureKit, macos.InputGlobalEvent)
		require.Error(t, err)
		require.Nil(t, ctrl)
	})

	t.Run("Gamepad", func(t *testing.T) {
		old := native.MaaGamepadControllerCreate
		native.MaaGamepadControllerCreate = func(unsafe.Pointer, native.MaaGamepadType, uint64) uintptr { return 0 }
		defer func() { native.MaaGamepadControllerCreate = old }()
		ctrl, err := NewGamepadController(nil, GamepadTypeXbox360, 0)
		require.Error(t, err)
		require.Nil(t, ctrl)
	})

	t.Run("AndroidNative", func(t *testing.T) {
		old := native.MaaAndroidNativeControllerCreate
		native.MaaAndroidNativeControllerCreate = func(string) uintptr { return 0 }
		defer func() { native.MaaAndroidNativeControllerCreate = old }()
		ctrl, err := NewAndroidNativeController("{}")
		require.Error(t, err)
		require.Nil(t, ctrl)
	})

	t.Run("HarmonyOS", func(t *testing.T) {
		old := native.MaaHarmonyOSControllerCreate
		native.MaaHarmonyOSControllerCreate = func(string, string, uint64, uint64, string, string) uintptr { return 0 }
		defer func() { native.MaaHarmonyOSControllerCreate = old }()
		ctrl, err := NewHarmonyOSController("hdc", "", harmonyos.ScreencapDefault, harmonyos.InputDefault, "", "")
		require.Error(t, err)
		require.Nil(t, ctrl)
	})

	t.Run("IPC", func(t *testing.T) {
		old := native.MaaIpcControllerCreate
		native.MaaIpcControllerCreate = func(string) uintptr { return 0 }
		defer func() { native.MaaIpcControllerCreate = old }()
		ctrl, err := NewIPCController(`{"endpoint":"tcp://127.0.0.1:1","token":"test-token"}`)
		require.Error(t, err)
		require.Nil(t, ctrl)
	})

	t.Run("Replay", func(t *testing.T) {
		old := native.MaaReplayControllerCreate
		native.MaaReplayControllerCreate = func(string) uintptr { return 0 }
		defer func() { native.MaaReplayControllerCreate = old }()
		ctrl, err := NewReplayController(t.TempDir() + "/replay.jsonl")
		require.Error(t, err)
		require.Nil(t, ctrl)
	})

	t.Run("Record", func(t *testing.T) {
		inner := createBlankController(t)
		defer inner.Destroy()
		old := native.MaaRecordControllerCreate
		native.MaaRecordControllerCreate = func(uintptr, string) uintptr { return 0 }
		defer func() { native.MaaRecordControllerCreate = old }()
		ctrl, err := NewRecordController(inner, t.TempDir()+"/record.jsonl")
		require.Error(t, err)
		require.Nil(t, ctrl)
	})

	t.Run("Custom", func(t *testing.T) {
		old := native.MaaCustomControllerCreateV2
		native.MaaCustomControllerCreateV2 = func(callbacks unsafe.Pointer, arg uintptr, version uint32, size uint64) uintptr {
			require.Equal(t, unsafe.Pointer(customControllerCallbacksHandle), callbacks)
			require.NotZero(t, arg)
			require.EqualValues(t, 1, version)
			require.EqualValues(t, unsafe.Sizeof(MaaCustomControllerCallbacks{}), size)
			return 0
		}
		defer func() { native.MaaCustomControllerCreateV2 = old }()
		ctrl, err := NewCustomController(&BlankController{})
		require.Error(t, err)
		require.Nil(t, ctrl)
	})
}

// TestNewCustomController_Nil pins the nil-guard contract.
func TestNewCustomController_Nil(t *testing.T) {
	ctrl, err := NewCustomController(nil)
	require.Error(t, err)
	require.Nil(t, ctrl)
}

// TestNewRecordController_Nil pins the nil-guard contract.
func TestNewRecordController_Nil(t *testing.T) {
	ctrl, err := NewRecordController(nil, "/tmp/unused.jsonl")
	require.Error(t, err)
	require.Nil(t, ctrl)
}

func TestNewCustomControllerFromLibrary_NULRejectedBeforeNative(t *testing.T) {
	// The native call is the boundary to the dynamic loader. Invalid C strings
	// must fail even when native code would accept the prefix before the NUL.
	calls := 0
	replaceNativeForTest(t, &native.MaaCustomControllerCreateFromLibrary, func(path, config string) uintptr {
		calls++
		require.Equal(t, "library", path)
		require.Equal(t, "{}", config)
		return 0
	})
	for _, tc := range []struct{ path, config string }{
		{"", "{}"},
		{"library\x00suffix", "{}"},
		{"library", "{}\x00suffix"},
	} {
		ctrl, err := NewCustomControllerFromLibrary(tc.path, tc.config)
		require.Error(t, err)
		require.Nil(t, ctrl)
	}
	require.Zero(t, calls)
	ctrl, err := NewCustomControllerFromLibrary("library", "")
	require.Error(t, err)
	require.Nil(t, ctrl)
	require.Equal(t, 1, calls)
}

func TestNewHarmonyOSController_Validation(t *testing.T) {
	// Only the arguments this wrapper validates are covered here; a null
	// native handle is exercised by TestNewControllers_NativeCreateFailure.
	for _, tc := range []struct {
		name                     string
		path, serial, cfg, agent string
	}{
		{name: "empty path"},
		{name: "path with NUL", path: "hdc\x00x"},
		{name: "serial with NUL", path: "hdc", serial: "device\x00x"},
		{name: "config with NUL", path: "hdc", cfg: "{}\x00x"},
		{name: "agent with NUL", path: "hdc", agent: "agent\x00x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl, err := NewHarmonyOSController(tc.path, tc.serial, harmonyos.ScreencapDefault, harmonyos.InputDefault, tc.cfg, tc.agent)
			require.Error(t, err)
			require.Nil(t, ctrl)
		})
	}
}

func TestNewHarmonyOSController_NativeLifecycle(t *testing.T) {
	postConnection := native.MaaControllerPostConnection
	var connectHandles []uintptr
	replaceNativeForTest(t, &native.MaaControllerPostConnection, func(handle uintptr) int64 {
		connectHandles = append(connectHandles, handle)
		return postConnection(handle)
	})
	before := liveNativeObjects.Load()
	ctrl, err := NewHarmonyOSController(filepath.Join(t.TempDir(), "missing-hdc"), "test-device", harmonyos.ScreencapDefault, harmonyos.InputDefault, "", "")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, ctrl.Destroy()) })
	require.Empty(t, connectHandles, "construction must not submit a connection job, even if that job would fail")
	require.False(t, ctrl.Connected())
	require.Equal(t, before+1, liveNativeObjects.Load())

	job, err := ctrl.PostConnect()
	require.NoError(t, err)
	require.Equal(t, []uintptr{ctrl.handle}, connectHandles)
	require.True(t, job.Wait().Failure())
	require.False(t, ctrl.Connected())
	require.NoError(t, ctrl.Destroy())
	require.NoError(t, ctrl.Destroy())
	require.Equal(t, before, liveNativeObjects.Load())
}
