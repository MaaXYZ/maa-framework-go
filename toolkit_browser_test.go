package maa

import (
	"testing"

	"github.com/MaaXYZ/maa-framework-go/v4/controller/browser"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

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
