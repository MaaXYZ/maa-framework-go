// Package browser defines Chrome connection and input options.
package browser

// ConnectionMode controls which browser to use.
type ConnectionMode int32

const (
	ConnectionAttach   ConnectionMode = 0
	ConnectionLaunch   ConnectionMode = 1
	ConnectionEndpoint ConnectionMode = 2
)

// InputMethod selects mouse or single-touch input.
type InputMethod uint64

const (
	InputNone    InputMethod = 0
	InputMouse   InputMethod = 1
	InputTouch   InputMethod = 2
	InputDefault             = InputMouse
)

// Connection defaults to attaching to the local Chrome profile.
// Endpoint accepts a CDP HTTP or browser WebSocket URL. Launch opens URL
// in a separate browser. Only Launch uses Executable, Headless and the
// optional Width and Height pair. UserDataDir applies to Attach and Launch.
type Connection struct {
	Mode          ConnectionMode
	UserDataDir   string
	Endpoint      string
	URL           string
	Executable    string
	Headless      bool
	Width, Height int32
}
