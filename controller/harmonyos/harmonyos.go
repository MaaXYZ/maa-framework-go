// Package harmonyos defines methods for host-side HarmonyOS HDC controllers.
package harmonyos

// ScreencapMethod selects the allowed capture methods. The controller tries
// snapshot_display first when both methods are enabled.
type ScreencapMethod uint64

const (
	ScreencapNone                   ScreencapMethod = 0
	ScreencapSnapshotDisplayAndRecv ScreencapMethod = 1
	ScreencapScreenCap              ScreencapMethod = 2
	ScreencapAll                                    = ScreencapSnapshotDisplayAndRecv | ScreencapScreenCap
	ScreencapDefault                                = ScreencapAll
)

// InputMethod selects HDC input methods.
type InputMethod uint64

const (
	InputNone     InputMethod = 0
	InputHdcShell InputMethod = 1
	InputAll                  = InputHdcShell
	InputDefault              = InputAll
)
