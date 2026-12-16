package maa

import (
	"testing"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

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
