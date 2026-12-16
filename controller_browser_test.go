package maa

import (
	"testing"

	"github.com/MaaXYZ/maa-framework-go/v4/controller/browser"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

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

func TestBrowserPageSnapshot(t *testing.T) {
	replaceNativeForTest(t, &native.MaaToolkitBrowserPageFindAll, func(c *native.MaaBrowserConnection, list uintptr) bool {
		require.Equal(t, int32(browser.ConnectionEndpoint), c.Mode)
		require.NotNil(t, c.Endpoint)
		require.Nil(t, c.UserDataDir)
		return true
	})
	replaceNativeForTest(t, &native.MaaToolkitBrowserPageListSize, func(uintptr) uint64 { return 1 })
	replaceNativeForTest(t, &native.MaaToolkitBrowserPageListAt, func(uintptr, uint64) uintptr { return 42 })
	replaceNativeForTest(t, &native.MaaToolkitBrowserPageGetTargetId, func(uintptr) string { return "tab" })
	replaceNativeForTest(t, &native.MaaToolkitBrowserPageGetTitle, func(uintptr) string { return "Title" })
	replaceNativeForTest(t, &native.MaaToolkitBrowserPageGetUrl, func(uintptr) string { return "http://localhost/" })
	pages, err := FindBrowserPages(browser.Connection{Mode: browser.ConnectionEndpoint, Endpoint: "http://localhost:9222"})
	require.NoError(t, err)
	require.Equal(t, []*BrowserPage{{TargetID: "tab", Title: "Title", URL: "http://localhost/"}}, pages)
}
