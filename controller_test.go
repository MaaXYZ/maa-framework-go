package maa

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/MaaXYZ/maa-framework-go/v4/controller/adb"
	"github.com/MaaXYZ/maa-framework-go/v4/controller/browser"
	"github.com/MaaXYZ/maa-framework-go/v4/controller/harmonyos"
	"github.com/MaaXYZ/maa-framework-go/v4/controller/ios"
	"github.com/MaaXYZ/maa-framework-go/v4/controller/macos"
	"github.com/MaaXYZ/maa-framework-go/v4/controller/win32"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

func createBlankController(t *testing.T) *Controller {
	ctrl, err := NewBlankController()
	require.NoError(t, err)
	require.NotNil(t, ctrl)
	return ctrl
}

func TestNewLinuxController_InvalidConfig(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux controller is only available on Linux")
	}

	ctrl, err := NewLinuxController(`{}`)
	require.Error(t, err)
	require.Nil(t, ctrl)
}

func TestController_PostConnectNativeInvalidID(t *testing.T) {
	ctrl := createBlankController(t)
	defer ctrl.Destroy()

	replaceNativeForTest(t, &native.MaaControllerPostConnection, func(uintptr) int64 { return 0 })

	job, err := ctrl.PostConnect()
	require.Error(t, err)
	require.NotNil(t, job)
	require.True(t, job.Failure())
	require.True(t, job.Done())
	require.ErrorIs(t, job.Error(), err)
}

func TestController_PostScreencapNativeInvalidID(t *testing.T) {
	ctrl := createBlankController(t)
	defer ctrl.Destroy()

	replaceNativeForTest(t, &native.MaaControllerPostScreencap, func(uintptr) int64 { return 0 })

	job, err := ctrl.PostScreencap()
	require.Error(t, err)
	require.NotNil(t, job)
	require.True(t, job.Failure())
	require.True(t, job.Done())
	require.ErrorIs(t, job.Error(), err)
}

func TestController_PostActions(t *testing.T) {
	mustSucceed := func(t *testing.T, job *Job, err error) {
		t.Helper()
		require.NoError(t, err)
		require.True(t, job.Wait().Success())
	}

	cases := []struct {
		name string
		run  func(t *testing.T, ctrl *Controller)
	}{
		{"Click", func(t *testing.T, ctrl *Controller) {
			job, err := ctrl.PostClick(100, 200)
			mustSucceed(t, job, err)
		}},
		{"Swipe", func(t *testing.T, ctrl *Controller) {
			job, err := ctrl.PostSwipe(100, 200, 400, 300, 2*time.Second)
			mustSucceed(t, job, err)
		}},
		{"ClickKey", func(t *testing.T, ctrl *Controller) {
			job, err := ctrl.PostClickKey(4)
			mustSucceed(t, job, err)
		}},
		{"InputText", func(t *testing.T, ctrl *Controller) {
			job, err := ctrl.PostInputText("Hello World")
			mustSucceed(t, job, err)
		}},
		{"StartApp", func(t *testing.T, ctrl *Controller) {
			job, err := ctrl.PostStartApp("com.android.settings")
			mustSucceed(t, job, err)
		}},
		{"StopApp", func(t *testing.T, ctrl *Controller) {
			job, err := ctrl.PostStopApp("com.android.settings")
			mustSucceed(t, job, err)
		}},
		{"TouchDown", func(t *testing.T, ctrl *Controller) {
			job, err := ctrl.PostTouchDown(0, 100, 200, 1000)
			mustSucceed(t, job, err)
		}},
		{"TouchMove", func(t *testing.T, ctrl *Controller) {
			downJob, err := ctrl.PostTouchDown(0, 100, 200, 1000)
			mustSucceed(t, downJob, err)
			moveJob, err := ctrl.PostTouchMove(0, 200, 300, 1000)
			mustSucceed(t, moveJob, err)
		}},
		{"TouchUp", func(t *testing.T, ctrl *Controller) {
			downJob, err := ctrl.PostTouchDown(0, 100, 200, 1000)
			mustSucceed(t, downJob, err)
			moveJob, err := ctrl.PostTouchMove(0, 200, 300, 1000)
			mustSucceed(t, moveJob, err)
			upJob, err := ctrl.PostTouchUp(0)
			mustSucceed(t, upJob, err)
		}},
		{"KeyDown", func(t *testing.T, ctrl *Controller) {
			job, err := ctrl.PostKeyDown(4)
			mustSucceed(t, job, err)
		}},
		{"KeyUp", func(t *testing.T, ctrl *Controller) {
			downJob, err := ctrl.PostKeyDown(4)
			mustSucceed(t, downJob, err)
			upJob, err := ctrl.PostKeyUp(4)
			mustSucceed(t, upJob, err)
		}},
		{"Inactive", func(t *testing.T, ctrl *Controller) {
			job, err := ctrl.PostInactive()
			mustSucceed(t, job, err)
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := createBlankController(t)
			defer ctrl.Destroy()

			connectJob, err := ctrl.PostConnect()
			require.NoError(t, err)
			require.True(t, connectJob.Wait().Success())

			tc.run(t, ctrl)
		})
	}
}

func TestController_CacheImageInto(t *testing.T) {
	ctrl := createBlankController(t)
	defer ctrl.Destroy()
	connectJob, err := ctrl.PostConnect()
	require.NoError(t, err)
	isConnected := connectJob.Wait().Success()
	require.True(t, isConnected)
	screencapJob, err := ctrl.PostScreencap()
	require.NoError(t, err)
	screencaped := screencapJob.Wait().Success()
	require.True(t, screencaped)

	img1, err := ctrl.CacheImageInto(nil)
	require.NoError(t, err)
	require.NotNil(t, img1)

	reused := image.NewRGBA(img1.Bounds())
	img2, err := ctrl.CacheImageInto(reused)
	require.NoError(t, err)
	require.NotNil(t, img2)
	require.Same(t, reused, img2)

	mismatch := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img3, err := ctrl.CacheImageInto(mismatch)
	require.NoError(t, err)
	require.NotNil(t, img3)
	require.NotSame(t, mismatch, img3)
}

func TestBlankController_UUID(t *testing.T) {
	uuid, ok := (&BlankController{}).RequestUUID()
	require.True(t, ok)
	require.Equal(t, "blank-controller", uuid)

	ctrl := createBlankController(t)
	defer ctrl.Destroy()
	connectJob, err := ctrl.PostConnect()
	require.NoError(t, err)
	isConnected := connectJob.Wait().Success()
	require.True(t, isConnected)
	got, err := ctrl.GetUUID()
	require.NoError(t, err)
	require.Equal(t, "blank-controller", got)
}

func TestBlankController_ScreencapImage(t *testing.T) {
	ctrl := createBlankController(t)
	defer ctrl.Destroy()
	connectJob, err := ctrl.PostConnect()
	require.NoError(t, err)
	isConnected := connectJob.Wait().Success()
	require.True(t, isConnected)
	screencapJob, err := ctrl.PostScreencap()
	require.NoError(t, err)
	screencaped := screencapJob.Wait().Success()
	require.True(t, screencaped)

	img, err := ctrl.CacheImage()
	require.NoError(t, err)
	require.Equal(t, image.Rect(0, 0, 1280, 720), img.Bounds())
	rgba, ok := img.(*image.RGBA)
	require.True(t, ok)
	require.Equal(t, color.RGBA{R: 0, G: 0, B: 0, A: 255}, rgba.RGBAAt(0, 0))
	require.Equal(t, color.RGBA{R: 0, G: 0, B: 0, A: 255}, rgba.RGBAAt(1279, 719))
}

func TestBlankController_GetInfo(t *testing.T) {
	info, ok := (&BlankController{}).GetInfo()
	require.True(t, ok)
	require.JSONEq(t, `{"type":"blank"}`, info)

	ctrl := createBlankController(t)
	defer ctrl.Destroy()
	connectJob, err := ctrl.PostConnect()
	require.NoError(t, err)
	isConnected := connectJob.Wait().Success()
	require.True(t, isConnected)
	nativeInfo, err := ctrl.GetInfo()
	require.NoError(t, err)
	var parsed map[string]any
	require.NoError(t, json.Unmarshal([]byte(nativeInfo), &parsed))
	require.Equal(t, "custom", parsed["type"],
		"the framework overwrites the type key for every custom controller")
}

func TestBlankController_PostScrollRelativeMoveShell(t *testing.T) {
	ctrl := createBlankController(t)
	defer ctrl.Destroy()
	connectJob, err := ctrl.PostConnect()
	require.NoError(t, err)
	isConnected := connectJob.Wait().Success()
	require.True(t, isConnected)

	scrollJob, err := ctrl.PostScroll(10, 20)
	require.NoError(t, err)
	scrolled := scrollJob.Wait().Success()
	require.True(t, scrolled)

	moveJob, err := ctrl.PostRelativeMove(-5, 5)
	require.NoError(t, err)
	moved := moveJob.Wait().Success()
	require.True(t, moved)

	shellJob, err := ctrl.PostShell("true", 2*time.Second)
	require.NoError(t, err)
	shellDone := shellJob.Wait().Success()
	require.True(t, shellDone)
}

func TestController_SetBackgroundManagedKeys(t *testing.T) {
	ctrl := createBlankController(t)
	defer ctrl.Destroy()

	for _, keys := range [][]int32{{0x41, 0x42, 0x100}, {}, nil} {
		calls := 0
		replaceNativeForTest(t, &native.MaaControllerSetOption, func(handle uintptr, option native.MaaCtrlOption, value unsafe.Pointer, size uint64) bool {
			calls++
			require.Equal(t, ctrl.handle, handle)
			require.Equal(t, native.MaaCtrlOption_BackgroundManagedKeys, option)
			require.Equal(t, uint64(len(keys)*4), size)
			require.NotNil(t, value)
			if len(keys) > 0 {
				require.Equal(t, keys, unsafe.Slice((*int32)(value), len(keys)))
			}
			return true
		})
		require.NoError(t, ctrl.SetBackgroundManagedKeys(keys))
		require.Equal(t, 1, calls)
	}

	replaceNativeForTest(t, &native.MaaControllerSetOption, func(uintptr, native.MaaCtrlOption, unsafe.Pointer, uint64) bool { return false })
	require.Error(t, ctrl.SetBackgroundManagedKeys([]int32{0x41}))
	require.NoError(t, ctrl.Destroy())
	replaceNativeForTest(t, &native.MaaControllerSetOption, func(uintptr, native.MaaCtrlOption, unsafe.Pointer, uint64) bool {
		t.Fatal("closed controller called the native setter")
		return true
	})
	require.ErrorIs(t, ctrl.SetBackgroundManagedKeys(nil), ErrClosed)
}

// TestController_SetMouseLockFollow_NonWin32Fails pins that mouse-lock-follow
// is rejected for controllers that are not Win32 message-input controllers:
// the blank controller is a custom controller, so the native option call fails.
func TestController_SetMouseLockFollow_NonWin32Fails(t *testing.T) {
	ctrl := createBlankController(t)
	defer ctrl.Destroy()
	require.Error(t, ctrl.SetMouseLockFollow(true))
	require.Error(t, ctrl.SetMouseLockFollow(false))
}

func TestBrowserConnection(t *testing.T) {
	launch := browser.Connection{Mode: browser.ConnectionLaunch, URL: "https://example.org", Headless: true, Width: 1024, Height: 768}
	ctrl, err := NewBrowserController("", launch, browser.InputTouch)
	require.NoError(t, err)
	require.False(t, ctrl.Connected())
	require.NoError(t, ctrl.Destroy())
	_, err = NewBrowserController("tab", launch, browser.InputMouse)
	require.Error(t, err)
	_, err = FindBrowserPages(launch)
	require.Error(t, err)
	launch.Height = 0
	_, err = NewBrowserController("", launch, browser.InputMouse)
	require.Error(t, err)
	_, err = FindBrowserPages(browser.Connection{Mode: browser.ConnectionEndpoint, Endpoint: "http://localhost\x00ignored"})
	require.Error(t, err)
	_, err = NewBrowserController("tab", browser.Connection{Mode: browser.ConnectionMode(99)}, browser.InputMouse)
	require.ErrorContains(t, err, "invalid browser connection mode")
	_, err = NewBrowserController("", browser.Connection{Mode: browser.ConnectionAttach}, browser.InputNone)
	require.ErrorContains(t, err, "invalid browser input method")
	_, err = FindBrowserPages(browser.Connection{Mode: browser.ConnectionMode(99)})
	require.ErrorContains(t, err, "invalid browser connection mode")
}

type shellRecorder struct {
	BlankController
	mu      sync.Mutex
	cmd     string
	timeout int64
	output  string
}

func (s *shellRecorder) Shell(cmd string, timeout int64) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cmd = cmd
	s.timeout = timeout
	return s.output, true
}

func shellOutputTestCases() []struct {
	name   string
	output string
} {
	return []struct {
		name   string
		output string
	}{
		{name: "empty", output: ""},
		{name: "plain", output: "shell output"},
		{name: "embedded NUL", output: "before\x00after"},
		{name: "leading NUL", output: "\x00after"},
		{name: "trailing NUL", output: "before\x00"},
		{name: "multiple NUL", output: "before\x00\x00middle\x00after"},
		{name: "UTF-8 with NUL", output: "中文\x00输出"},
	}
}

func newShellOutputTestController(t *testing.T, output string) (*Controller, *shellRecorder) {
	t.Helper()
	rec := &shellRecorder{output: output}
	ctrl, err := NewCustomController(rec)
	require.NoError(t, err)
	t.Cleanup(func() { destroyEventually(t, ctrl) })

	job, err := ctrl.PostConnect()
	require.NoError(t, err)
	require.True(t, job.Wait().Success())
	return ctrl, rec
}

// TestController_PostShellAndGetShellOutput_PreservesBytes pins the shell
// contract on a custom controller implementing Shell: PostShell succeeds, the
// timeout is forwarded in milliseconds, and GetShellOutput returns every
// callback output byte including embedded NULs.
func TestController_PostShellAndGetShellOutput_PreservesBytes(t *testing.T) {
	for _, tc := range shellOutputTestCases() {
		t.Run(tc.name, func(t *testing.T) {
			ctrl, rec := newShellOutputTestController(t, tc.output)
			job, err := ctrl.PostShell("test command", time.Second)
			require.NoError(t, err)
			require.True(t, job.Wait().Success())

			output, err := ctrl.GetShellOutput()
			require.NoError(t, err)
			require.Equal(t, tc.output, output)

			rec.mu.Lock()
			require.Equal(t, "test command", rec.cmd)
			require.Equal(t, int64(1000), rec.timeout)
			rec.mu.Unlock()
		})
	}
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return cond()
}

// recordingSink records controller action events for dispatch assertions.
type recordingSink struct {
	mu      sync.Mutex
	events  []EventStatus
	details []ControllerActionDetail
}

func (s *recordingSink) OnControllerAction(ctrl *Controller, event EventStatus, detail ControllerActionDetail) {
	// The controller view handed to the sink must be usable: reading the
	// UUID inside the callback goes through the same borrowed handle.
	_, _ = ctrl.GetUUID()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, event)
	s.details = append(s.details, detail)
}

func (s *recordingSink) snapshot() (events []EventStatus, details []ControllerActionDetail) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]EventStatus{}, s.events...), append([]ControllerActionDetail{}, s.details...)
}

func (s *recordingSink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.events)
}

func (s *recordingSink) find(action string, event EventStatus) (ControllerActionDetail, bool) {
	events, details := s.snapshot()
	for i, e := range events {
		if e == event && details[i].Action == action {
			return details[i], true
		}
	}
	return ControllerActionDetail{}, false
}

// TestController_SinkDispatch pins the Controller.Action event contract: a
// sink registered via AddSink receives Starting and Succeeded events for a
// posted action, with the detail JSON decoded into ControllerActionDetail and
// a usable borrowed controller view; RemoveSink and ClearSinks stop delivery.
func TestController_SinkDispatch(t *testing.T) {
	ctrl := createBlankController(t)
	defer ctrl.Destroy()
	connectJob, err := ctrl.PostConnect()
	require.NoError(t, err)
	require.True(t, connectJob.Wait().Success())

	sink := &recordingSink{}
	sinkID := ctrl.AddSink(sink)
	require.NotZero(t, sinkID)

	clickJob, err := ctrl.PostClick(11, 22)
	require.NoError(t, err)
	require.True(t, clickJob.Wait().Success())

	require.True(t, waitFor(t, 5*time.Second, func() bool {
		_, okStart := sink.find("click", EventStatusStarting)
		_, okDone := sink.find("click", EventStatusSucceeded)
		return okStart && okDone
	}), "expected click Starting and Succeeded events, got statuses %v", func() []EventStatus {
		events, _ := sink.snapshot()
		return events
	}())

	startDetail, ok := sink.find("click", EventStatusStarting)
	require.True(t, ok)
	require.Equal(t, "blank-controller", startDetail.UUID)
	require.Equal(t, "custom", startDetail.Info["type"])
	// ClickParam serializes as {"point": [x, y], "contact": n, "pressure": n}.
	require.Equal(t, []any{float64(11), float64(22)}, startDetail.Param["point"])
	require.Equal(t, float64(0), startDetail.Param["contact"])
	require.Equal(t, float64(1), startDetail.Param["pressure"])
	require.NotZero(t, startDetail.CtrlID)

	// RemoveSink stops delivery of later actions. Dispatch happens while the
	// action executes, so a completed job plus a grace window proves the
	// removed sink received nothing.
	ctrl.RemoveSink(sinkID)
	countAfterRemove := sink.count()
	scrollJob, err := ctrl.PostScroll(120, -120)
	require.NoError(t, err)
	require.True(t, scrollJob.Wait().Success())
	time.Sleep(200 * time.Millisecond)
	require.Equal(t, countAfterRemove, sink.count(), "events must stop after RemoveSink")

	// ClearSinks also stops delivery.
	sink2 := &recordingSink{}
	require.NotZero(t, ctrl.AddSink(sink2))
	ctrl.ClearSinks()
	countAfterClear := sink2.count()
	keyJob, err := ctrl.PostClickKey(4)
	require.NoError(t, err)
	require.True(t, keyJob.Wait().Success())
	time.Sleep(200 * time.Millisecond)
	require.Equal(t, countAfterClear, sink2.count(), "events must stop after ClearSinks")

	// OnControllerAction routes the same events through the function adapter.
	var adapterMu sync.Mutex
	adapterSeen := 0
	adapterID := ctrl.OnControllerAction(func(EventStatus, ControllerActionDetail) {
		adapterMu.Lock()
		defer adapterMu.Unlock()
		adapterSeen++
	})
	require.NotZero(t, adapterID)
	inactiveJob, err := ctrl.PostInactive()
	require.NoError(t, err)
	require.True(t, inactiveJob.Wait().Success())
	require.True(t, waitFor(t, 5*time.Second, func() bool {
		adapterMu.Lock()
		defer adapterMu.Unlock()
		return adapterSeen > 0
	}), "OnControllerAction adapter must receive events")
}

// touchRecorder is a custom controller that routes clicks and swipes through
// touch events (UseMouseDownAndUpInsteadOfClick) and records every touch
// call, so contact and pressure forwarding can be asserted.
type touchRecorder struct {
	BlankController
	mu    sync.Mutex
	downs []touchCall
	moves []touchCall
	ups   []int32
}

type touchCall struct {
	contact  int32
	x, y     int32
	pressure int32
}

func (r *touchRecorder) GetFeature() ControllerFeature {
	return ControllerFeatureUseMouseDownAndUpInsteadOfClick
}

func (r *touchRecorder) TouchDown(contact int32, x int32, y int32, pressure int32) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.downs = append(r.downs, touchCall{contact: contact, x: x, y: y, pressure: pressure})
	return true
}

func (r *touchRecorder) TouchMove(contact int32, x int32, y int32, pressure int32) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.moves = append(r.moves, touchCall{contact: contact, x: x, y: y, pressure: pressure})
	return true
}

func (r *touchRecorder) TouchUp(contact int32) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ups = append(r.ups, contact)
	return true
}

// TestController_PostClickV2_PostSwipeV2_ForwardContactAndPressure pins that
// on a controller using touch-down/up for clicks and swipes, the V2 post APIs
// forward contact and pressure through the native pipeline to TouchDown,
// TouchMove, and TouchUp.
func TestController_PostClickV2_PostSwipeV2_ForwardContactAndPressure(t *testing.T) {
	rec := &touchRecorder{}
	ctrl, err := NewCustomController(rec)
	require.NoError(t, err)
	defer ctrl.Destroy()
	connectJob, err := ctrl.PostConnect()
	require.NoError(t, err)
	require.True(t, connectJob.Wait().Success())

	clickJob, err := ctrl.PostClickV2(10, 20, 2, 500)
	require.NoError(t, err)
	require.True(t, clickJob.Wait().Success())

	rec.mu.Lock()
	require.Equal(t, []touchCall{{contact: 2, x: 10, y: 20, pressure: 500}}, rec.downs)
	require.Equal(t, []int32{2}, rec.ups)
	rec.mu.Unlock()

	swipeJob, err := ctrl.PostSwipeV2(1, 2, 3, 4, 50*time.Millisecond, 3, 250)
	require.NoError(t, err)
	require.True(t, swipeJob.Wait().Success())

	rec.mu.Lock()
	require.Equal(t, touchCall{contact: 3, x: 1, y: 2, pressure: 250}, rec.downs[1])
	require.NotEmpty(t, rec.moves)
	require.Equal(t, touchCall{contact: 3, x: 3, y: 4, pressure: 250}, rec.moves[len(rec.moves)-1])
	require.Equal(t, []int32{2, 3}, rec.ups)
	rec.mu.Unlock()
}

// TestController_GetResolution_RawVersusScaled pins that GetResolution
// reports the raw device resolution while CacheImage is scaled to the
// configured screenshot target.
func TestController_GetResolution_RawVersusScaled(t *testing.T) {
	ctrl := createBlankController(t)
	defer ctrl.Destroy()
	connectJob, err := ctrl.PostConnect()
	require.NoError(t, err)
	require.True(t, connectJob.Wait().Success())
	screencapJob, err := ctrl.PostScreencap()
	require.NoError(t, err)
	require.True(t, screencapJob.Wait().Success())

	width, height, err := ctrl.GetResolution()
	require.NoError(t, err)
	require.Equal(t, int32(1280), width)
	require.Equal(t, int32(720), height)

	require.NoError(t, ctrl.SetScreenshot(WithScreenshotTargetShortSide(360)))
	scaledJob, err := ctrl.PostScreencap()
	require.NoError(t, err)
	require.True(t, scaledJob.Wait().Success())

	img, err := ctrl.CacheImage()
	require.NoError(t, err)
	require.Equal(t, image.Rect(0, 0, 640, 360), img.Bounds())

	width, height, err = ctrl.GetResolution()
	require.NoError(t, err)
	require.Equal(t, int32(1280), width)
	require.Equal(t, int32(720), height)
}

func TestController_CloseBarrier(t *testing.T) {
	t.Run("InvalidJobRepostsBarrier", func(t *testing.T) {
		const handle = uintptr(876543)
		initControllerStore(handle)
		ctrl := newOwnedController(handle)
		var destroyed, posts atomic.Int32
		var accepting atomic.Bool
		var barrierStatus atomic.Int32
		barrierStatus.Store(int32(StatusRunning))
		replaceNativeForTest(t, &native.MaaControllerDestroy, func(uintptr) { destroyed.Add(1) })
		replaceNativeForTest(t, &native.MaaControllerStatus, func(_ uintptr, id int64) int32 {
			if id != 1 {
				return barrierStatus.Load()
			}
			return int32(StatusInvalid)
		})
		replaceNativeForTest(t, &native.MaaControllerPostInactive, func(uintptr) int64 {
			posts.Add(1)
			if accepting.Load() {
				return int64(posts.Load()) + 1
			}
			return 0
		})
		job := newJob(1, ctrl.status, ctrl.wait, ctrl.state)
		require.Equal(t, StatusInvalid, job.Status())
		require.ErrorIs(t, ctrl.Destroy(), ErrInUse)
		require.Zero(t, destroyed.Load())
		accepting.Store(true)
		require.ErrorIs(t, ctrl.Destroy(), ErrInUse)
		require.ErrorIs(t, ctrl.Destroy(), ErrInUse)
		require.EqualValues(t, 2, posts.Load())
		barrierStatus.Store(int32(StatusInvalid))
		require.ErrorIs(t, ctrl.Destroy(), ErrInUse)
		require.ErrorIs(t, ctrl.Destroy(), ErrInUse)
		require.EqualValues(t, 3, posts.Load(), "an invalidated barrier must be reposted")
		barrierStatus.Store(int32(StatusSuccess))
		require.NoError(t, ctrl.Destroy())
		require.NoError(t, ctrl.Destroy())
		require.EqualValues(t, 1, destroyed.Load())
	})

	t.Run("StopInvalidatesCompletedBarrier", func(t *testing.T) {
		const handle = uintptr(876544)
		initControllerStore(handle)
		ctrl := newOwnedController(handle)
		var posts atomic.Int32
		replaceNativeForTest(t, &native.MaaControllerDestroy, func(uintptr) {})
		replaceNativeForTest(t, &native.MaaControllerStatus, func(uintptr, int64) int32 { return int32(StatusSuccess) })
		replaceNativeForTest(t, &native.MaaControllerPostInactive, func(uintptr) int64 { return int64(posts.Add(1)) })
		ctrl.state.markJobsUncertain()
		require.ErrorIs(t, ctrl.Destroy(), ErrInUse)
		// A subsequent stop invalidates the first completed barrier's proof.
		ctrl.state.markJobsUncertain()
		require.ErrorIs(t, ctrl.Destroy(), ErrInUse)
		require.EqualValues(t, 2, posts.Load())
		require.NoError(t, ctrl.Destroy())
	})
}

func TestNewIOSController_ValidationAndNativeFailure(t *testing.T) {
	calls := 0
	replaceNativeForTest(t, &native.MaaIOSControllerCreate, func(udid string, methods uint64, connection int32, config string) uintptr {
		calls++
		require.Equal(t, "device-udid", udid)
		require.Equal(t, ^uint64(0), methods)
		require.Equal(t, int32(ios.ConnectionWiFi), connection)
		require.Equal(t, `{"wifi_address":"192.0.2.1"}`, config)
		return 0
	})
	for _, udid := range []string{"", "device\x00suffix"} {
		requireControllerRejectedBeforeNative(t, &calls, func() (*Controller, error) {
			return NewIOSController(udid, ios.ScreencapDefault, ios.ConnectionAuto, "")
		})
	}
	requireControllerRejectedBeforeNative(t, &calls, func() (*Controller, error) {
		return NewIOSController("device-udid", ios.ScreencapDefault, ios.ConnectionAuto, "{}\x00ignored")
	})
	require.Zero(t, calls)

	before := liveNativeObjects.Load()
	requireControllerCreateFailure(t, func() (*Controller, error) {
		return NewIOSController("device-udid", ios.ScreencapDefault, ios.ConnectionWiFi, `{"wifi_address":"192.0.2.1"}`)
	})
	require.Equal(t, 1, calls)
	require.Equal(t, before, liveNativeObjects.Load())
}

func TestNewIOSController_OwnedLifecycle(t *testing.T) {
	const handle = uintptr(0x7654321)
	destroyed := 0
	replaceNativeForTest(t, &native.MaaIOSControllerCreate, func(_ string, _ uint64, _ int32, config string) uintptr {
		require.Empty(t, config, "empty configuration must keep native defaults")
		return handle
	})
	replaceNativeForTest(t, &native.MaaControllerDestroy, func(got uintptr) {
		require.Equal(t, handle, got)
		destroyed++
	})
	before := liveNativeObjects.Load()
	ctrl, err := NewIOSController("device", ios.ScreencapScreenshotService, ios.ConnectionUSB, "")
	require.NoError(t, err)
	requireOwnedControllerCreated(t, ctrl, before)
	requireOwnedControllerDestroyed(t, ctrl, before, func() int { return destroyed })
}

func TestNewIOSController_RealNativeLifecycle(t *testing.T) {
	before := liveNativeObjects.Load()
	ctrl, err := NewIOSController("go-binding-test-device", ios.ScreencapScreenshotService, ios.ConnectionAuto, "{}")
	require.NoError(t, err)
	requireOwnedControllerCreated(t, ctrl, before)
	require.False(t, ctrl.Connected(), "construction must not connect to a device")
	requireOwnedControllerDestroyed(t, ctrl, before, nil)
}

const windowsIPCLaunchCommand = `"C:\Program Files\Example\Example.exe" --windowed`

func TestNewIPCController_Validation(t *testing.T) {
	// Only the arguments this wrapper validates are covered here; descriptor
	// shapes rejected by the native parser are exercised by
	// TestNewControllers_NativeCreateFailure. Errors must not echo the token.
	for _, descriptor := range []string{
		"",
		`{"endpoint":"tcp://127.0.0.1:1","token":"must-not-be-logged"}` + "\x00ignore",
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
	requireOwnedControllerCreated(t, ctrl, before)
	require.False(t, ctrl.Connected())
	require.Empty(t, connectHandles, "construction must not submit a connection job, even if submission would fail")
	info, err := ctrl.GetInfo()
	require.NoError(t, err)
	require.NotContains(t, info, "must-not-be-logged")
	job, err := ctrl.PostConnect()
	require.Error(t, err)
	require.True(t, job.Wait().Failure())
	require.Equal(t, []uintptr{ctrl.handle}, connectHandles)
	requireOwnedControllerDestroyed(t, ctrl, before, nil)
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

func TestNewMacOSController_GestureMethod(t *testing.T) {
	// The public constant must reach the native create call; the ABI value
	// itself is pinned by the macos.input constant family in api-check.
	var called bool
	replaceNativeForTest(t, &native.MaaMacOSControllerCreate, func(windowID uint32, screencap native.MaaMacOSScreencapMethod, input native.MaaMacOSInputMethod) uintptr {
		called = true
		require.Equal(t, uint32(42), windowID)
		require.Equal(t, native.MaaMacOSScreencapMethod_ScreenCaptureKit, screencap)
		require.Equal(t, native.MaaMacOSInputMethod_Gesture, input)
		return 0
	})

	ctrl, err := NewMacOSController(42, macos.ScreencapScreenCaptureKit, macos.InputGesture)
	require.True(t, called)
	require.Error(t, err)
	require.Nil(t, ctrl)
}

// TestNewControllers_NativeCreateFailure pins the constructor failure
// contract: when native creation returns a null handle, every constructor
// reports an error and returns a nil controller.
func TestNewControllers_NativeCreateFailure(t *testing.T) {
	t.Run("Adb", func(t *testing.T) {
		replaceNativeForTest(t, &native.MaaAdbControllerCreate, func(string, string, uint64, uint64, string, string) uintptr { return 0 })
		requireControllerCreateFailure(t, func() (*Controller, error) {
			return NewAdbController("adb", "127.0.0.1:5555", adb.ScreencapDefault, adb.InputDefault, "{}", "")
		})
	})

	t.Run("Browser", func(t *testing.T) {
		replaceNativeForTest(t, &native.MaaBrowserControllerCreate, func(string, *native.MaaBrowserConnection, uint64) uintptr { return 0 })
		requireControllerCreateFailure(t, func() (*Controller, error) {
			return NewBrowserController("", browser.Connection{Mode: browser.ConnectionLaunch}, browser.InputMouse)
		})
	})

	t.Run("PlayCover", func(t *testing.T) {
		replaceNativeForTest(t, &native.MaaPlayCoverControllerCreate, func(string, string) uintptr { return 0 })
		requireControllerCreateFailure(t, func() (*Controller, error) { return NewPlayCoverController("127.0.0.1:5555", "com.example.app") })
	})

	t.Run("Win32", func(t *testing.T) {
		replaceNativeForTest(t, &native.MaaWin32ControllerCreate, func(unsafe.Pointer, uint64, uint64, uint64) uintptr { return 0 })
		requireControllerCreateFailure(t, func() (*Controller, error) {
			return NewWin32Controller(nil, win32.ScreencapForeground, win32.InputSeize, win32.InputSeize)
		})
	})

	t.Run("MacOS", func(t *testing.T) {
		replaceNativeForTest(t, &native.MaaMacOSControllerCreate, func(uint32, native.MaaMacOSScreencapMethod, native.MaaMacOSInputMethod) uintptr { return 0 })
		requireControllerCreateFailure(t, func() (*Controller, error) {
			return NewMacOSController(0, macos.ScreencapScreenCaptureKit, macos.InputGlobalEvent)
		})
	})

	t.Run("Gamepad", func(t *testing.T) {
		replaceNativeForTest(t, &native.MaaGamepadControllerCreate, func(unsafe.Pointer, native.MaaGamepadType, uint64) uintptr { return 0 })
		requireControllerCreateFailure(t, func() (*Controller, error) { return NewGamepadController(nil, GamepadTypeXbox360, 0) })
	})

	t.Run("AndroidNative", func(t *testing.T) {
		replaceNativeForTest(t, &native.MaaAndroidNativeControllerCreate, func(string) uintptr { return 0 })
		requireControllerCreateFailure(t, func() (*Controller, error) { return NewAndroidNativeController("{}") })
	})

	t.Run("HarmonyOS", func(t *testing.T) {
		replaceNativeForTest(t, &native.MaaHarmonyOSControllerCreate, func(string, string, uint64, uint64, string, string) uintptr { return 0 })
		requireControllerCreateFailure(t, func() (*Controller, error) {
			return NewHarmonyOSController("hdc", "", harmonyos.ScreencapDefault, harmonyos.InputDefault, "", "")
		})
	})

	t.Run("IPC", func(t *testing.T) {
		replaceNativeForTest(t, &native.MaaIpcControllerCreate, func(string) uintptr { return 0 })
		requireControllerCreateFailure(t, func() (*Controller, error) {
			return NewIPCController(`{"endpoint":"tcp://127.0.0.1:1","token":"test-token"}`)
		})
	})

	t.Run("Replay", func(t *testing.T) {
		replaceNativeForTest(t, &native.MaaReplayControllerCreate, func(string) uintptr { return 0 })
		requireControllerCreateFailure(t, func() (*Controller, error) { return NewReplayController(t.TempDir() + "/replay.jsonl") })
	})

	t.Run("Record", func(t *testing.T) {
		inner := createBlankController(t)
		defer inner.Destroy()
		replaceNativeForTest(t, &native.MaaRecordControllerCreate, func(uintptr, string) uintptr { return 0 })
		requireControllerCreateFailure(t, func() (*Controller, error) { return NewRecordController(inner, t.TempDir()+"/record.jsonl") })
	})

	t.Run("Custom", func(t *testing.T) {
		replaceNativeForTest(t, &native.MaaCustomControllerCreateV2, func(callbacks unsafe.Pointer, arg uintptr, version uint32, size uint64) uintptr {
			require.Equal(t, unsafe.Pointer(customControllerCallbacksHandle), callbacks)
			require.NotZero(t, arg)
			require.EqualValues(t, 1, version)
			require.EqualValues(t, unsafe.Sizeof(MaaCustomControllerCallbacks{}), size)
			return 0
		})
		requireControllerCreateFailure(t, func() (*Controller, error) { return NewCustomController(&BlankController{}) })
	})
}

// TestNewCustomController_Nil pins the nil-guard contract.
func TestNewCustomController_Nil(t *testing.T) {
	requireControllerCreateFailure(t, func() (*Controller, error) {
		return NewCustomController(nil)
	})
}

func TestCustomController_CreateFailureRollsBack(t *testing.T) {
	customControllerCallbacksAgentsMutex.RLock()
	before := len(customControllerCallbacksAgents)
	customControllerCallbacksAgentsMutex.RUnlock()
	replaceNativeForTest(t, &native.MaaCustomControllerCreateV2, func(unsafe.Pointer, uintptr, uint32, uint64) uintptr { return 0 })
	for range 2 {
		ctrl, err := NewBlankController()
		require.Error(t, err)
		require.Nil(t, ctrl)
	}
	customControllerCallbacksAgentsMutex.RLock()
	after := len(customControllerCallbacksAgents)
	customControllerCallbacksAgentsMutex.RUnlock()
	require.Equal(t, before, after)
}

// TestNewRecordController_Nil pins the nil-guard contract.
func TestNewRecordController_Nil(t *testing.T) {
	requireControllerCreateFailure(t, func() (*Controller, error) {
		return NewRecordController(nil, "/tmp/unused.jsonl")
	})
}

func TestRecordController_RemainsValidAfterExternalInnerViewExpires(t *testing.T) {
	inner, err := NewBlankController()
	require.NoError(t, err)
	defer func() { require.NoError(t, inner.Destroy()) }()

	external := &Controller{handle: inner.handle, state: newExternalHandleState(inner.handle)}
	recordingPath := filepath.Join(t.TempDir(), "recording.jsonl")
	recorded, err := NewRecordController(external, recordingPath)
	require.NoError(t, err)
	defer func() { require.NoError(t, recorded.Destroy()) }()

	external.state.expire()
	_, err = external.GetInfo()
	require.ErrorIs(t, err, ErrClosed)
	_, err = recorded.GetInfo()
	require.NoError(t, err)
}

func TestNewCustomControllerFromLibrary_NULRejectedBeforeNative(t *testing.T) {
	// The native call is the boundary to the dynamic loader. Invalid C strings
	// must fail even when native code would accept the prefix before the NUL.
	calls := 0
	replaceNativeForTest(t, &native.MaaCustomControllerCreateFromLibrary, func(path, config string) uintptr {
		calls++
		require.Equal(t, "library", path)
		require.Equal(t, "{}", config)
		return 0
	})
	for _, tc := range []struct{ path, config string }{
		{"", "{}"},
		{"library\x00suffix", "{}"},
		{"library", "{}\x00suffix"},
	} {
		requireControllerRejectedBeforeNative(t, &calls, func() (*Controller, error) {
			return NewCustomControllerFromLibrary(tc.path, tc.config)
		})
	}
	require.Zero(t, calls)
	requireControllerCreateFailure(t, func() (*Controller, error) {
		return NewCustomControllerFromLibrary("library", "")
	})
	require.Equal(t, 1, calls)
}

func TestNewHarmonyOSController_Validation(t *testing.T) {
	// Only the arguments this wrapper validates are covered here; a null
	// native handle is exercised by TestNewControllers_NativeCreateFailure.
	calls := 0
	replaceNativeForTest(t, &native.MaaHarmonyOSControllerCreate, func(string, string, uint64, uint64, string, string) uintptr {
		calls++
		return 0
	})
	for _, tc := range []struct {
		name                     string
		path, serial, cfg, agent string
	}{
		{name: "empty path"},
		{name: "path with NUL", path: "hdc\x00x"},
		{name: "serial with NUL", path: "hdc", serial: "device\x00x"},
		{name: "config with NUL", path: "hdc", cfg: "{}\x00x"},
		{name: "agent with NUL", path: "hdc", agent: "agent\x00x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requireControllerRejectedBeforeNative(t, &calls, func() (*Controller, error) {
				return NewHarmonyOSController(tc.path, tc.serial, harmonyos.ScreencapDefault, harmonyos.InputDefault, tc.cfg, tc.agent)
			})
		})
	}
	require.Zero(t, calls)
}

func TestNewHarmonyOSController_NativeLifecycle(t *testing.T) {
	postConnection := native.MaaControllerPostConnection
	var connectHandles []uintptr
	replaceNativeForTest(t, &native.MaaControllerPostConnection, func(handle uintptr) int64 {
		connectHandles = append(connectHandles, handle)
		return postConnection(handle)
	})
	before := liveNativeObjects.Load()
	ctrl, err := NewHarmonyOSController(filepath.Join(t.TempDir(), "missing-hdc"), "test-device", harmonyos.ScreencapDefault, harmonyos.InputDefault, "", "")
	require.NoError(t, err)
	requireOwnedControllerCreated(t, ctrl, before)
	require.False(t, ctrl.Connected())
	require.Empty(t, connectHandles, "construction must not submit a connection job, even if that job would fail")

	job, err := ctrl.PostConnect()
	require.NoError(t, err)
	require.Equal(t, []uintptr{ctrl.handle}, connectHandles)
	require.True(t, job.Wait().Failure())
	require.False(t, ctrl.Connected())
	requireOwnedControllerDestroyed(t, ctrl, before, nil)
}

func TestNewHarmonyOSControllerWithOptions_Methods(t *testing.T) {
	for _, tc := range []struct {
		name    string
		opts    []HarmonyOSControllerOption
		capture harmonyos.ScreencapMethod
		input   harmonyos.InputMethod
	}{
		{name: "defaults", capture: harmonyos.ScreencapDefault, input: harmonyos.InputDefault},
		{
			name: "overrides",
			opts: []HarmonyOSControllerOption{
				WithHarmonyOSScreencapMethod(harmonyos.ScreencapSnapshotDisplayAndRecv),
				nil,
				WithHarmonyOSScreencapMethod(harmonyos.ScreencapScreenCap),
				WithHarmonyOSInputMethod(harmonyos.InputNone),
			},
			capture: harmonyos.ScreencapScreenCap,
			input:   harmonyos.InputNone,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			create := native.MaaHarmonyOSControllerCreate
			replaceNativeForTest(t, &native.MaaHarmonyOSControllerCreate, func(path, serial string, capture, input uint64, config, agentPath string) uintptr {
				require.Equal(t, "hdc", path)
				require.Equal(t, "test-device", serial)
				require.Equal(t, uint64(tc.capture), capture)
				require.Equal(t, uint64(tc.input), input)
				require.Equal(t, "{}", config)
				require.Empty(t, agentPath)
				return create(path, serial, capture, input, config, agentPath)
			})
			ctrl, err := NewHarmonyOSControllerWithOptions("hdc", "test-device", tc.opts...)
			require.NoError(t, err)
			require.NoError(t, ctrl.Destroy())
		})
	}
}

func TestNewHarmonyOSController_FakeHDC(t *testing.T) {
	path := os.Getenv("MAA_TEST_FAKE_HDC")
	if path == "" {
		t.Skip("set MAA_TEST_FAKE_HDC to MaaFramework's MaaHarmonyOSFakeHdc test executable")
	}
	const scenario = "auto_single"
	root := filepath.Join(t.TempDir(), scenario)
	t.Setenv("MAA_FAKE_HDC_SCENARIO", scenario)
	t.Setenv("MAA_FAKE_HDC_ROOT", root)

	ctrl, err := NewHarmonyOSControllerWithOptions(path, "")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, ctrl.Destroy()) })
	require.NoFileExists(t, filepath.Join(root, "argv.jsonl"), "construction must not launch HDC")
	job, err := ctrl.PostConnect()
	require.NoError(t, err)
	require.True(t, job.Wait().Success())
	uuid, err := ctrl.GetUUID()
	require.NoError(t, err)
	require.Equal(t, "Fake Model@fake-auto", uuid)

	require.NoError(t, ctrl.SetScreenshot(WithScreenshotUseRawSize(true)))
	job, err = ctrl.PostScreencap()
	require.NoError(t, err)
	require.True(t, job.Wait().Success())
	img, err := ctrl.CacheImage()
	require.NoError(t, err)
	// HDC reconciles the 10x20 capture with the fixture's 20x40 display.
	require.Equal(t, 20, img.Bounds().Dx())
	require.Equal(t, 40, img.Bounds().Dy())
	job, err = ctrl.PostClick(2, 3)
	require.NoError(t, err)
	require.True(t, job.Wait().Success())

	job, err = ctrl.PostShell("echo hello", 5*time.Second)
	require.NoError(t, err)
	require.True(t, job.Wait().Success())
	output, err := ctrl.GetShellOutput()
	require.NoError(t, err)
	require.Equal(t, "hello\n", output)
}

var gradientPattern = repeatGrayRow([]uint8{0, 85, 170, 255}, 4)

// gradientNearest8x8 doubles the pattern by repeating every source pixel.
var gradientNearest8x8 = repeatGrayRow([]uint8{0, 0, 85, 85, 170, 170, 255, 255}, 8)

// gradientLinear8x8 is the same upscale through cv::INTER_LINEAR, observed
// through the real custom-controller screenshot pipeline.
var gradientLinear8x8 = repeatGrayRow([]uint8{0, 21, 64, 106, 149, 191, 234, 255}, 8)

func repeatGrayRow(row []uint8, height int) [][]uint8 {
	rows := make([][]uint8, height)
	for i := range rows {
		rows[i] = row
	}
	return rows
}

// screenshotOptionPermutations returns every ordering of three composed options.
func screenshotOptionPermutations(a, b, c ScreenshotOption) [][3]ScreenshotOption {
	opts := [3]ScreenshotOption{a, b, c}
	orders := [][3]int{
		{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0},
	}
	perms := make([][3]ScreenshotOption, 0, len(orders))
	for _, order := range orders {
		perms = append(perms, [3]ScreenshotOption{opts[order[0]], opts[order[1]], opts[order[2]]})
	}
	return perms
}

func createPatternScreenshotController(t *testing.T, img image.Image) *Controller {
	t.Helper()
	ctrl, err := NewCustomController(&fixedScreenshotController{img: img})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, ctrl.Destroy()) })
	job, err := ctrl.PostConnect()
	require.NoError(t, err)
	require.True(t, job.Wait().Success())
	return ctrl
}

func captureScreenshot(t *testing.T, ctrl *Controller) image.Image {
	t.Helper()
	job, err := ctrl.PostScreencap()
	require.NoError(t, err)
	require.True(t, job.Wait().Success())
	img, err := ctrl.CacheImage()
	require.NoError(t, err)
	require.NotNil(t, img)
	return img
}

// grayRows builds an opaque grayscale image from row-major 8-bit values.
func grayRows(rows [][]uint8) image.Image {
	height := len(rows)
	width := len(rows[0])
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y, row := range rows {
		for x, value := range row {
			img.SetRGBA(x, y, color.RGBA{R: value, G: value, B: value, A: 255})
		}
	}
	return img
}

func requireGrayPixels(t *testing.T, img image.Image, want [][]uint8) {
	t.Helper()
	require.Equal(t, image.Pt(len(want[0]), len(want)), img.Bounds().Size())
	got := make([][]uint8, len(want))
	for y := range want {
		got[y] = make([]uint8, len(want[y]))
		for x := range want[y] {
			r, _, _, _ := img.At(x, y).RGBA()
			got[y][x] = uint8(r >> 8)
		}
	}
	require.Equal(t, want, got)
}

type setOptionCall struct {
	key  native.MaaCtrlOption
	vals [2]int32
}

func setOptionKeys(calls []setOptionCall) []native.MaaCtrlOption {
	keys := make([]native.MaaCtrlOption, len(calls))
	for i, call := range calls {
		keys[i] = call.key
	}
	return keys
}

// installSetOptionRecorder replaces the native setter with a spy that records
// calls and forwards them to the real setter. When failKey is not
// MaaCtrlOption_Invalid, that single key fails instead. The original function
// is always restored through cleanup; tests that use this helper must not run
// in parallel.
func installSetOptionRecorder(t *testing.T, failKey native.MaaCtrlOption) (*[]setOptionCall, func()) {
	t.Helper()
	original := native.MaaControllerSetOption
	calls := make([]setOptionCall, 0, 4)
	restore := replaceNativeForTest(t, &native.MaaControllerSetOption, func(ctrl uintptr, key native.MaaCtrlOption, value unsafe.Pointer, valSize uint64) bool {
		call := setOptionCall{key: key}
		if key == native.MaaCtrlOption_ScreenshotUseRawSize {
			if *(*bool)(value) {
				call.vals[0] = 1
			}
		} else {
			if valSize >= uint64(unsafe.Sizeof(int32(0))) {
				call.vals[0] = *(*int32)(value)
			}
			if valSize >= 2*uint64(unsafe.Sizeof(int32(0))) {
				call.vals[1] = *(*int32)(unsafe.Add(value, unsafe.Sizeof(int32(0))))
			}
		}
		calls = append(calls, call)
		if key == failKey {
			return false
		}
		return original(ctrl, key, value, valSize)
	})
	return &calls, restore
}

func TestController_ScreenshotOptions_TargetMethodRawPermutations(t *testing.T) {
	targets := []struct {
		name string
		opt  ScreenshotOption
		want image.Point
	}{
		{"long side", WithScreenshotTargetLongSide(300), image.Pt(300, 150)},
		{"short side", WithScreenshotTargetShortSide(100), image.Pt(200, 100)},
		{"expand", WithScreenshotTargetExpand(120, 60), image.Pt(120, 60)},
	}
	for _, target := range targets {
		t.Run(target.name, func(t *testing.T) {
			ctrl := createScreenshotController(t, 400, 200)
			perms := screenshotOptionPermutations(
				target.opt,
				WithScreenshotResizeMethod(ScreenshotResizeMethodLinear),
				WithScreenshotUseRawSize(false),
			)
			for i, perm := range perms {
				t.Run(fmt.Sprintf("order_%d", i+1), func(t *testing.T) {
					// Start each ordering with a different target and raw mode active,
					// so earlier successful calls cannot hide a skipped setting.
					require.NoError(t, ctrl.SetScreenshot(
						WithScreenshotTargetLongSide(80),
						WithScreenshotResizeMethod(ScreenshotResizeMethodNearestNeighbor),
					))
					require.NoError(t, ctrl.SetScreenshot(WithScreenshotUseRawSize(true)))
					require.NoError(t, ctrl.SetScreenshot(perm[0], perm[1], perm[2]))
					requireScreenshotSize(t, ctrl, target.want.X, target.want.Y)
				})
			}
		})
	}
}

func TestController_ScreenshotOptions_InterpolationPixels(t *testing.T) {
	ctrl := createPatternScreenshotController(t, grayRows(gradientPattern))
	for _, tc := range []struct {
		name           string
		opts           []ScreenshotOption
		want           [][]uint8
		baselineMethod ScreenshotResizeMethod
	}{
		{
			"nearest target first",
			[]ScreenshotOption{
				WithScreenshotTargetLongSide(8),
				WithScreenshotResizeMethod(ScreenshotResizeMethodNearestNeighbor),
				WithScreenshotUseRawSize(false),
			},
			gradientNearest8x8,
			ScreenshotResizeMethodLinear,
		},
		{
			"nearest method first",
			[]ScreenshotOption{
				WithScreenshotResizeMethod(ScreenshotResizeMethodNearestNeighbor),
				WithScreenshotTargetLongSide(8),
				WithScreenshotUseRawSize(false),
			},
			gradientNearest8x8,
			ScreenshotResizeMethodLinear,
		},
		{
			"linear target first",
			[]ScreenshotOption{
				WithScreenshotTargetLongSide(8),
				WithScreenshotResizeMethod(ScreenshotResizeMethodLinear),
				WithScreenshotUseRawSize(false),
			},
			gradientLinear8x8,
			ScreenshotResizeMethodNearestNeighbor,
		},
		{
			"linear raw size first",
			[]ScreenshotOption{
				WithScreenshotUseRawSize(false),
				WithScreenshotResizeMethod(ScreenshotResizeMethodLinear),
				WithScreenshotTargetLongSide(8),
			},
			gradientLinear8x8,
			ScreenshotResizeMethodNearestNeighbor,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Each case must change the target, method, and raw mode to produce
			// its expected pixels, even if an earlier case already succeeded.
			require.NoError(t, ctrl.SetScreenshot(
				WithScreenshotTargetLongSide(4),
				WithScreenshotResizeMethod(tc.baselineMethod),
			))
			require.NoError(t, ctrl.SetScreenshot(WithScreenshotUseRawSize(true)))
			require.NoError(t, ctrl.SetScreenshot(tc.opts...))
			requireGrayPixels(t, captureScreenshot(t, ctrl), tc.want)
		})
	}
}

func TestController_ScreenshotOptions_RawRetainsTargetAndMethod(t *testing.T) {
	ctrl := createPatternScreenshotController(t, grayRows(gradientPattern))
	for i, opts := range [][]ScreenshotOption{
		{WithScreenshotUseRawSize(true), WithScreenshotResizeMethod(ScreenshotResizeMethodLinear)},
		{WithScreenshotResizeMethod(ScreenshotResizeMethodLinear), WithScreenshotUseRawSize(true)},
	} {
		t.Run(fmt.Sprintf("order_%d", i+1), func(t *testing.T) {
			require.NoError(t, ctrl.SetScreenshot(
				WithScreenshotTargetLongSide(8),
				WithScreenshotResizeMethod(ScreenshotResizeMethodNearestNeighbor),
			))
			requireGrayPixels(t, captureScreenshot(t, ctrl), gradientNearest8x8)

			// Enabling raw size keeps the target and accepts a new interpolation method.
			require.NoError(t, ctrl.SetScreenshot(opts...))
			requireGrayPixels(t, captureScreenshot(t, ctrl), gradientPattern)

			// Disabling raw size resumes scaling with the retained target and the
			// interpolation method stored while raw mode was active.
			require.NoError(t, ctrl.SetScreenshot(WithScreenshotUseRawSize(false)))
			requireGrayPixels(t, captureScreenshot(t, ctrl), gradientLinear8x8)
		})
	}
}

func TestController_ScreenshotOptions_RejectsInvalidInput(t *testing.T) {
	ctrl := createScreenshotController(t, 400, 200)
	require.NoError(t, ctrl.SetScreenshot(WithScreenshotTargetLongSide(300)))
	requireScreenshotSize(t, ctrl, 300, 150)

	calls, _ := installSetOptionRecorder(t, native.MaaCtrlOption_Invalid)

	for _, tc := range []struct {
		name string
		opts []ScreenshotOption
		want string
	}{
		{
			"long side zero",
			[]ScreenshotOption{WithScreenshotTargetLongSide(0)},
			"invalid screenshot target long side: 0",
		},
		{
			"long side negative",
			[]ScreenshotOption{WithScreenshotTargetLongSide(-1)},
			"invalid screenshot target long side: -1",
		},
		{
			"short side zero",
			[]ScreenshotOption{WithScreenshotTargetShortSide(0)},
			"invalid screenshot target short side: 0",
		},
		{
			"expand zero width",
			[]ScreenshotOption{WithScreenshotTargetExpand(0, 72)},
			"invalid screenshot target expand: 0x72",
		},
		{
			"expand negative height",
			[]ScreenshotOption{WithScreenshotTargetExpand(128, -1)},
			"invalid screenshot target expand: 128x-1",
		},
		{
			"interpolation below range",
			[]ScreenshotOption{WithScreenshotResizeMethod(-1)},
			"invalid screenshot resize method: -1",
		},
		{
			"interpolation above range",
			[]ScreenshotOption{WithScreenshotResizeMethod(5)},
			"invalid screenshot resize method: 5",
		},
		{
			"duplicate long side",
			[]ScreenshotOption{WithScreenshotTargetLongSide(100), WithScreenshotTargetLongSide(100)},
			"duplicate screenshot option: target long side",
		},
		{
			"duplicate interpolation",
			[]ScreenshotOption{
				WithScreenshotResizeMethod(ScreenshotResizeMethodLinear),
				WithScreenshotResizeMethod(ScreenshotResizeMethodLinear),
			},
			"duplicate screenshot option: resize method",
		},
		{
			"duplicate raw true",
			[]ScreenshotOption{WithScreenshotUseRawSize(true), WithScreenshotUseRawSize(true)},
			"duplicate screenshot option: use raw size",
		},
		{
			"conflict long side then short side",
			[]ScreenshotOption{WithScreenshotTargetLongSide(200), WithScreenshotTargetShortSide(100)},
			"conflicting screenshot targets: target long side and target short side",
		},
		{
			"conflict short side then long side",
			[]ScreenshotOption{WithScreenshotTargetShortSide(100), WithScreenshotTargetLongSide(200)},
			"conflicting screenshot targets: target short side and target long side",
		},
		{
			"conflict long side then expand",
			[]ScreenshotOption{WithScreenshotTargetLongSide(200), WithScreenshotTargetExpand(128, 72)},
			"conflicting screenshot targets: target long side and target expand",
		},
		{
			"conflict short side then expand",
			[]ScreenshotOption{WithScreenshotTargetShortSide(100), WithScreenshotTargetExpand(128, 72)},
			"conflicting screenshot targets: target short side and target expand",
		},
		{
			"conflict raw true then long side",
			[]ScreenshotOption{WithScreenshotUseRawSize(true), WithScreenshotTargetLongSide(200)},
			"conflicting screenshot options: use raw size true and target long side",
		},
		{
			"conflict long side then raw true",
			[]ScreenshotOption{WithScreenshotTargetLongSide(200), WithScreenshotUseRawSize(true)},
			"conflicting screenshot options: use raw size true and target long side",
		},
		{
			"conflict raw true then short side",
			[]ScreenshotOption{WithScreenshotUseRawSize(true), WithScreenshotTargetShortSide(100)},
			"conflicting screenshot options: use raw size true and target short side",
		},
		{
			"conflict raw true then expand",
			[]ScreenshotOption{WithScreenshotUseRawSize(true), WithScreenshotTargetExpand(128, 72)},
			"conflicting screenshot options: use raw size true and target expand",
		},
		{
			"valid target then invalid interpolation",
			[]ScreenshotOption{WithScreenshotTargetLongSide(200), WithScreenshotResizeMethod(5)},
			"screenshot option 2: invalid screenshot resize method: 5",
		},
		{
			"valid interpolation then invalid target",
			[]ScreenshotOption{WithScreenshotResizeMethod(ScreenshotResizeMethodLinear), WithScreenshotTargetShortSide(0)},
			"screenshot option 2: invalid screenshot target short side: 0",
		},
		{
			"valid raw false then invalid expand",
			[]ScreenshotOption{WithScreenshotUseRawSize(false), WithScreenshotTargetExpand(0, 0)},
			"screenshot option 2: invalid screenshot target expand: 0x0",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := len(*calls)
			err := ctrl.SetScreenshot(tc.opts...)
			require.ErrorContains(t, err, tc.want)
			// Prevalidation must reject the whole call before any native setter runs.
			require.Len(t, *calls, before)
		})
	}

	requireScreenshotSize(t, ctrl, 300, 150)
}

func TestController_ScreenshotOptions_PrevalidationKeepsState(t *testing.T) {
	ctrl := createScreenshotController(t, 400, 200)
	require.NoError(t, ctrl.SetScreenshot(WithScreenshotTargetLongSide(300)))
	requireScreenshotSize(t, ctrl, 300, 150)

	for _, opts := range [][]ScreenshotOption{
		{WithScreenshotTargetLongSide(200), WithScreenshotResizeMethod(5)},
		{WithScreenshotTargetShortSide(0), WithScreenshotResizeMethod(ScreenshotResizeMethodLinear)},
		{WithScreenshotTargetExpand(0, 0)},
	} {
		require.Error(t, ctrl.SetScreenshot(opts...))
		requireScreenshotSize(t, ctrl, 300, 150)
	}
}

func TestController_ScreenshotOptions_AcceptsBoundaryValues(t *testing.T) {
	t.Run("minimum positive targets", func(t *testing.T) {
		ctrl := createScreenshotController(t, 100, 100)
		for _, tc := range []struct {
			name string
			opt  ScreenshotOption
		}{
			{"long side", WithScreenshotTargetLongSide(1)},
			{"short side", WithScreenshotTargetShortSide(1)},
			{"expand", WithScreenshotTargetExpand(1, 1)},
		} {
			t.Run(tc.name, func(t *testing.T) {
				require.NoError(t, ctrl.SetScreenshot(tc.opt))
				requireScreenshotSize(t, ctrl, 1, 1)
			})
		}
	})

	t.Run("all interpolation values", func(t *testing.T) {
		ctrl := createScreenshotController(t, 100, 100)
		for method := ScreenshotResizeMethod(0); method <= 4; method++ {
			t.Run(fmt.Sprintf("method_%d", method), func(t *testing.T) {
				require.NoError(t, ctrl.SetScreenshot(
					WithScreenshotTargetLongSide(50),
					WithScreenshotResizeMethod(method),
				))
				requireScreenshotSize(t, ctrl, 50, 50)
			})
		}
	})
}

func TestController_ScreenshotOptions_EmptyAndNilAreNoops(t *testing.T) {
	ctrl := createScreenshotController(t, 400, 200)
	require.NoError(t, ctrl.SetScreenshot(WithScreenshotTargetLongSide(300)))
	requireScreenshotSize(t, ctrl, 300, 150)

	require.NoError(t, ctrl.SetScreenshot())
	require.NoError(t, ctrl.SetScreenshot(nil))
	requireScreenshotSize(t, ctrl, 300, 150)

	// Nil options interspersed with valid ones do not block application.
	require.NoError(t, ctrl.SetScreenshot(
		nil,
		WithScreenshotTargetExpand(120, 60),
		nil,
		WithScreenshotResizeMethod(ScreenshotResizeMethodLinear),
		WithScreenshotUseRawSize(false),
		nil,
	))
	requireScreenshotSize(t, ctrl, 120, 60)

	calls, _ := installSetOptionRecorder(t, native.MaaCtrlOption_Invalid)
	require.NoError(t, ctrl.SetScreenshot())
	require.NoError(t, ctrl.SetScreenshot(nil, nil))
	require.Empty(t, *calls)

	require.NoError(t, ctrl.SetScreenshot(nil, WithScreenshotTargetLongSide(300), nil))
	require.Equal(t, []native.MaaCtrlOption{native.MaaCtrlOption_ScreenshotTargetLongSide}, setOptionKeys(*calls))
}

func TestController_ScreenshotOptions_ClosedController(t *testing.T) {
	calls, _ := installSetOptionRecorder(t, native.MaaCtrlOption_Invalid)

	var zero Controller
	require.ErrorIs(t, zero.SetScreenshot(WithScreenshotTargetLongSide(100)), ErrClosed)
	require.ErrorIs(t, zero.SetScreenshot(), ErrClosed)
	require.ErrorIs(t, zero.SetScreenshot(nil), ErrClosed)

	ctrl, err := NewCustomController(&fixedScreenshotController{
		img: image.NewRGBA(image.Rect(0, 0, 400, 200)),
	})
	require.NoError(t, err)
	require.NoError(t, ctrl.Destroy())
	require.ErrorIs(t, ctrl.SetScreenshot(WithScreenshotTargetLongSide(100)), ErrClosed)
	require.ErrorIs(t, ctrl.SetScreenshot(), ErrClosed)
	require.ErrorIs(t, ctrl.SetScreenshot(nil), ErrClosed)

	require.Empty(t, *calls)
}

func TestController_ScreenshotOptions_NativeApplicationOrder(t *testing.T) {
	ctrl := createScreenshotController(t, 400, 200)
	calls, _ := installSetOptionRecorder(t, native.MaaCtrlOption_Invalid)

	// Options are applied natively as target, interpolation, then raw-size mode,
	// no matter how they are ordered by the caller.
	require.NoError(t, ctrl.SetScreenshot(
		WithScreenshotUseRawSize(false),
		WithScreenshotResizeMethod(ScreenshotResizeMethodLinear),
		WithScreenshotTargetLongSide(300),
	))
	require.Equal(t, []setOptionCall{
		{key: native.MaaCtrlOption_ScreenshotTargetLongSide, vals: [2]int32{300, 0}},
		{key: native.MaaCtrlOption_ScreenshotResizeMethod, vals: [2]int32{1, 0}},
		{key: native.MaaCtrlOption_ScreenshotUseRawSize, vals: [2]int32{0, 0}},
	}, *calls)

	before := len(*calls)
	require.NoError(t, ctrl.SetScreenshot(
		WithScreenshotTargetLongSide(200),
		WithScreenshotUseRawSize(false),
		WithScreenshotResizeMethod(ScreenshotResizeMethodArea),
	))
	require.Equal(t, []native.MaaCtrlOption{
		native.MaaCtrlOption_ScreenshotTargetLongSide,
		native.MaaCtrlOption_ScreenshotResizeMethod,
		native.MaaCtrlOption_ScreenshotUseRawSize,
	}, setOptionKeys((*calls)[before:]))
}

func TestController_ScreenshotOptions_NativeFailureStops(t *testing.T) {
	composed := []ScreenshotOption{
		WithScreenshotTargetLongSide(8),
		WithScreenshotResizeMethod(ScreenshotResizeMethodLinear),
		WithScreenshotUseRawSize(false),
	}
	createRawController := func(t *testing.T) *Controller {
		t.Helper()
		ctrl := createPatternScreenshotController(t, grayRows(gradientPattern))
		require.NoError(t, ctrl.SetScreenshot(WithScreenshotUseRawSize(true)))
		requireGrayPixels(t, captureScreenshot(t, ctrl), gradientPattern)
		return ctrl
	}

	t.Run("first setting fails", func(t *testing.T) {
		ctrl := createRawController(t)
		calls, _ := installSetOptionRecorder(t, native.MaaCtrlOption_ScreenshotTargetLongSide)

		err := ctrl.SetScreenshot(composed...)
		require.ErrorContains(t, err, "failed to set screenshot target long side")
		require.Equal(t, []native.MaaCtrlOption{native.MaaCtrlOption_ScreenshotTargetLongSide}, setOptionKeys(*calls))
		// The raw-size baseline is untouched because the failing setter is first.
		requireGrayPixels(t, captureScreenshot(t, ctrl), gradientPattern)
	})

	t.Run("middle setting fails", func(t *testing.T) {
		ctrl := createRawController(t)
		calls, restore := installSetOptionRecorder(t, native.MaaCtrlOption_ScreenshotResizeMethod)

		err := ctrl.SetScreenshot(composed...)
		require.ErrorContains(t, err, "failed to set screenshot resize method")
		require.Equal(t, []native.MaaCtrlOption{
			native.MaaCtrlOption_ScreenshotTargetLongSide,
			native.MaaCtrlOption_ScreenshotResizeMethod,
		}, setOptionKeys(*calls))
		requireGrayPixels(t, captureScreenshot(t, ctrl), gradientPattern)

		// The target applied before the failure is retained; raw-size mode was
		// never disabled because the failing setter stopped the call.
		restore()
		require.NoError(t, ctrl.SetScreenshot(WithScreenshotUseRawSize(false)))
		requireScreenshotSize(t, ctrl, 8, 8)
	})

	t.Run("last setting fails", func(t *testing.T) {
		ctrl := createRawController(t)
		calls, restore := installSetOptionRecorder(t, native.MaaCtrlOption_ScreenshotUseRawSize)

		err := ctrl.SetScreenshot(composed...)
		require.ErrorContains(t, err, "failed to set screenshot use raw size")
		require.Equal(t, []native.MaaCtrlOption{
			native.MaaCtrlOption_ScreenshotTargetLongSide,
			native.MaaCtrlOption_ScreenshotResizeMethod,
			native.MaaCtrlOption_ScreenshotUseRawSize,
		}, setOptionKeys(*calls))
		requireGrayPixels(t, captureScreenshot(t, ctrl), gradientPattern)

		// Earlier target and interpolation changes remain applied; only raw-size
		// mode was skipped.
		restore()
		require.NoError(t, ctrl.SetScreenshot(WithScreenshotUseRawSize(false)))
		requireGrayPixels(t, captureScreenshot(t, ctrl), gradientLinear8x8)
	})
}

type fixedScreenshotController struct {
	BlankController
	img image.Image
}

func (c *fixedScreenshotController) Screencap() (image.Image, bool) {
	return c.img, true
}

func createScreenshotController(t *testing.T, width, height int) *Controller {
	t.Helper()
	ctrl, err := NewCustomController(&fixedScreenshotController{
		img: image.NewRGBA(image.Rect(0, 0, width, height)),
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, ctrl.Destroy()) })
	job, err := ctrl.PostConnect()
	require.NoError(t, err)
	require.True(t, job.Wait().Success())
	return ctrl
}

func requireScreenshotSize(t *testing.T, ctrl *Controller, width, height int) {
	t.Helper()
	job, err := ctrl.PostScreencap()
	require.NoError(t, err)
	require.True(t, job.Wait().Success())
	img, err := ctrl.CacheImage()
	require.NoError(t, err)
	require.NotNil(t, img)
	require.Equal(t, image.Pt(width, height), img.Bounds().Size())
}

func TestController_ScreenshotTargetExpand_Size(t *testing.T) {
	for _, tc := range []struct {
		name              string
		raw, target, want image.Point
	}{
		{"landscape", image.Pt(400, 200), image.Pt(128, 72), image.Pt(144, 72)},
		{"portrait", image.Pt(200, 400), image.Pt(72, 128), image.Pt(72, 144)},
		{"same aspect ratio", image.Pt(400, 200), image.Pt(120, 60), image.Pt(120, 60)},
		{"upscale", image.Pt(100, 50), image.Pt(128, 72), image.Pt(144, 72)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := createScreenshotController(t, tc.raw.X, tc.raw.Y)
			require.NoError(t, ctrl.SetScreenshot(WithScreenshotTargetExpand(int32(tc.target.X), int32(tc.target.Y))))
			requireScreenshotSize(t, ctrl, tc.want.X, tc.want.Y)
		})
	}
}

func TestController_ScreenshotTargetExpand_ModeSwitching(t *testing.T) {
	ctrl := createScreenshotController(t, 400, 200)
	// Each step uses the same controller to verify that previous targets are reset
	// and cached output dimensions are refreshed when the mode changes.
	for _, step := range []struct {
		name string
		opts []ScreenshotOption
		want image.Point
	}{
		{"long side", []ScreenshotOption{WithScreenshotTargetLongSide(200)}, image.Pt(200, 100)},
		{"expand replaces long side", []ScreenshotOption{WithScreenshotTargetExpand(128, 72)}, image.Pt(144, 72)},
		{"short side replaces expand", []ScreenshotOption{WithScreenshotTargetShortSide(50)}, image.Pt(100, 50)},
		{"expand replaces short side", []ScreenshotOption{WithScreenshotTargetExpand(128, 72)}, image.Pt(144, 72)},
		{"raw size", []ScreenshotOption{WithScreenshotUseRawSize(true)}, image.Pt(400, 200)},
		{"expand ignored while raw", []ScreenshotOption{WithScreenshotTargetExpand(80, 20)}, image.Pt(400, 200)},
		{"restore expand", []ScreenshotOption{WithScreenshotUseRawSize(false)}, image.Pt(80, 40)},
	} {
		t.Run(step.name, func(t *testing.T) {
			require.NoError(t, ctrl.SetScreenshot(step.opts...))
			requireScreenshotSize(t, ctrl, step.want.X, step.want.Y)
		})
	}
}
