package maa

import (
	"encoding/json"
	"testing"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

const windowsIPCLaunchCommand = `"C:\Program Files\Example\Example.exe" --windowed`

func TestNewIPCController_Validation(t *testing.T) {
	for _, descriptor := range []string{
		"",
		`{"endpoint":"tcp://127.0.0.1:1","token":"must-not-be-logged"}` + "\x00ignore",
		`{"token":"must-not-be-logged"`,
		`{"endpoint":"tcp://192.0.2.1:1","token":"must-not-be-logged"}`,
		`{"endpoint":"tcp://127.0.0.1:0","token":"must-not-be-logged"}`,
		`{"endpoint":"tcp://127.0.0.1:1","token":""}`,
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

func TestPipeline_IPCAppTargets(t *testing.T) {
	pipeline := NewPipeline().
		AddNode(NewNode("Launch").SetAction(ActStartApp(windowsIPCLaunchCommand))).
		AddNode(NewNode("Stop").SetAction(ActStopApp("Example.exe")))
	encoded, err := json.Marshal(pipeline)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"Launch":{"action":{"type":"StartApp","param":{"package":"\"C:\\Program Files\\Example\\Example.exe\" --windowed"}}},
		"Stop":{"action":{"type":"StopApp","param":{"package":"Example.exe"}}}
	}`, string(encoded))
}
