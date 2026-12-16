package maa

import (
	"encoding/json"
	"image"
	"image/color"
	"runtime"
	"testing"
	"time"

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

	oldPost := native.MaaControllerPostConnection
	native.MaaControllerPostConnection = func(uintptr) int64 { return 0 }
	defer func() { native.MaaControllerPostConnection = oldPost }()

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

	oldPost := native.MaaControllerPostScreencap
	native.MaaControllerPostScreencap = func(uintptr) int64 { return 0 }
	defer func() { native.MaaControllerPostScreencap = oldPost }()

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
