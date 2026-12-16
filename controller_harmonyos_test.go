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
