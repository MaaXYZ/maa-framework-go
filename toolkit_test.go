package maa

import (
	"runtime"
	"testing"
	"unsafe"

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

func TestToolkit_FindGamescopeInstances(t *testing.T) {
	create := native.MaaToolkitGamescopeInstanceListCreate
	destroy := native.MaaToolkitGamescopeInstanceListDestroy
	findAll := native.MaaToolkitGamescopeInstanceFindAll
	size := native.MaaToolkitGamescopeInstanceListSize
	at := native.MaaToolkitGamescopeInstanceListAt
	displayNo := native.MaaToolkitGamescopeInstanceGetDisplayNo
	nodeID := native.MaaToolkitGamescopeInstanceGetPipeWireNodeId
	eisPath := native.MaaToolkitGamescopeInstanceGetEisSocketPath
	t.Cleanup(func() {
		native.MaaToolkitGamescopeInstanceListCreate = create
		native.MaaToolkitGamescopeInstanceListDestroy = destroy
		native.MaaToolkitGamescopeInstanceFindAll = findAll
		native.MaaToolkitGamescopeInstanceListSize = size
		native.MaaToolkitGamescopeInstanceListAt = at
		native.MaaToolkitGamescopeInstanceGetDisplayNo = displayNo
		native.MaaToolkitGamescopeInstanceGetPipeWireNodeId = nodeID
		native.MaaToolkitGamescopeInstanceGetEisSocketPath = eisPath
	})

	destroyed := 0
	native.MaaToolkitGamescopeInstanceListCreate = func() uintptr { return 1 }
	native.MaaToolkitGamescopeInstanceListDestroy = func(handle uintptr) {
		require.Equal(t, uintptr(1), handle)
		destroyed++
	}
	native.MaaToolkitGamescopeInstanceFindAll = func(buffer uintptr) bool { return buffer == 1 }
	native.MaaToolkitGamescopeInstanceListSize = func(list uintptr) uint64 { return 2 }
	native.MaaToolkitGamescopeInstanceListAt = func(list uintptr, index uint64) uintptr { return uintptr(index + 10) }
	native.MaaToolkitGamescopeInstanceGetDisplayNo = func(instance uintptr) uint32 { return uint32(instance - 10) }
	native.MaaToolkitGamescopeInstanceGetPipeWireNodeId = func(instance uintptr) uint32 { return uint32(instance + 100) }
	native.MaaToolkitGamescopeInstanceGetEisSocketPath = func(instance uintptr) string { return "socket" }

	instances, err := FindGamescopeInstances()
	require.NoError(t, err)
	require.Equal(t, []*GamescopeInstance{
		{DisplayNo: 0, PipeWireNodeID: 110, EisSocketPath: "socket"},
		{DisplayNo: 1, PipeWireNodeID: 111, EisSocketPath: "socket"},
	}, instances)
	require.Equal(t, 1, destroyed)

	native.MaaToolkitGamescopeInstanceListSize = func(uintptr) uint64 { return 0 }
	instances, err = FindGamescopeInstances()
	require.NoError(t, err)
	require.NotNil(t, instances)
	require.Empty(t, instances)
	require.Equal(t, 2, destroyed)

	native.MaaToolkitGamescopeInstanceListSize = func(uintptr) uint64 { return 2 }
	native.MaaToolkitGamescopeInstanceFindAll = func(uintptr) bool { return false }
	instances, err = FindGamescopeInstances()
	require.Error(t, err)
	require.Nil(t, instances)
	require.Equal(t, 3, destroyed)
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
