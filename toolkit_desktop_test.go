package maa

import (
	"testing"
	"unsafe"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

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
