package maa

import (
	"runtime"
	"testing"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/buffer"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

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
