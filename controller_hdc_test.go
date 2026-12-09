package maa

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MaaXYZ/maa-framework-go/v4/controller/harmonyos"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

func TestNewHarmonyOSController_Validation(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		path, serial, cfg, agent string
		capture                  harmonyos.ScreencapMethod
		input                    harmonyos.InputMethod
	}{
		{name: "empty path"},
		{name: "path with NUL", path: "hdc\x00x"},
		{name: "serial with NUL", path: "hdc", serial: "device\x00x"},
		{name: "config with NUL", path: "hdc", cfg: "{}\x00x"},
		{name: "agent with NUL", path: "hdc", agent: "agent\x00x"},
		{name: "non-object JSON config", path: "hdc", cfg: "[]"},
		{name: "unknown screencap bit", path: "hdc", capture: 1 << 63},
		{name: "unknown input bit", path: "hdc", input: 1 << 63},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl, err := NewHarmonyOSController(tc.path, tc.serial, tc.capture, tc.input, tc.cfg, tc.agent)
			require.Error(t, err)
			require.Nil(t, ctrl)
		})
	}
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
	t.Cleanup(func() { require.NoError(t, ctrl.Destroy()) })
	require.Empty(t, connectHandles, "construction must not submit a connection job, even if that job would fail")
	require.False(t, ctrl.Connected())
	require.Equal(t, before+1, liveNativeObjects.Load())

	job, err := ctrl.PostConnect()
	require.NoError(t, err)
	require.Equal(t, []uintptr{ctrl.handle}, connectHandles)
	require.True(t, job.Wait().Failure())
	require.False(t, ctrl.Connected())
	require.NoError(t, ctrl.Destroy())
	require.NoError(t, ctrl.Destroy())
	require.Equal(t, before, liveNativeObjects.Load())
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
