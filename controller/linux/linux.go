// Package linux defines method selectors for the JSON configuration accepted
// by maa.NewLinuxController.
package linux

// ScreencapMethod selects one Linux screencap backend.
type ScreencapMethod uint64

const (
	ScreencapNone ScreencapMethod = 0
	ScreencapWlr  ScreencapMethod = 1
	// ScreencapExtImage uses ext-image-copy-capture-v1 with wlr_socket_path.
	ScreencapExtImage ScreencapMethod = 1 << 1
	ScreencapPipeWire ScreencapMethod = 1 << 2
	// ScreencapWeston captures a Weston output via weston_socket_path.
	ScreencapWeston ScreencapMethod = 1 << 3
)

// InputMethod selects one Linux input backend.
type InputMethod uint64

const (
	InputNone   InputMethod = 0
	InputWlr    InputMethod = 1
	InputUInput InputMethod = 1 << 1
	InputLibei  InputMethod = 1 << 2
)
