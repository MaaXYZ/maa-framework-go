package maa

import (
	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
)

// MacOSPermission defines a macOS permission type.
type MacOSPermission = native.MaaMacOSPermission

// MacOS permission constants. The permission functions below are only
// effective on macOS; on other platforms they log and return false.
const (
	MacOSPermissionScreenCapture MacOSPermission = native.MaaMacOSPermissionScreenCapture
	MacOSPermissionAccessibility MacOSPermission = native.MaaMacOSPermissionAccessibility
)

// MacOSCheckPermission checks whether the given macOS permission has been granted.
func MacOSCheckPermission(perm MacOSPermission) bool {
	return native.MaaToolkitMacOSCheckPermission(perm)
}

// MacOSRequestPermission requests the given macOS permission by showing
// the system prompt, and reports whether the permission is currently
// granted. It does not wait for the user's response, so it may return
// false even though the prompt was just shown.
func MacOSRequestPermission(perm MacOSPermission) bool {
	return native.MaaToolkitMacOSRequestPermission(perm)
}

// MacOSRevealPermissionSettings opens the System Settings page for the given macOS permission.
// Returns true on success.
func MacOSRevealPermissionSettings(perm MacOSPermission) bool {
	return native.MaaToolkitMacOSRevealPermissionSettings(perm)
}
