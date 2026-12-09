package maa

import (
	"testing"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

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
