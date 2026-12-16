package maa

import (
	"errors"
	"fmt"

	"github.com/MaaXYZ/maa-framework-go/v4/controller/browser"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
)

// BrowserPage is a snapshot of an HTTP(S) tab.
type BrowserPage struct {
	TargetID string
	Title    string
	URL      string
}

// FindBrowserPages enumerates pages for Attach or Endpoint. Chrome may ask
// the user to authorize discovery. Reuse connection in NewBrowserController.
func FindBrowserPages(connection browser.Connection) ([]*BrowserPage, error) {
	if connection.Mode == browser.ConnectionLaunch {
		return nil, errors.New("Launch does not enumerate browser pages")
	}
	if !validBrowserConnectionMode(connection.Mode) {
		return nil, fmt.Errorf("invalid browser connection mode %d", connection.Mode)
	}
	raw, err := browserConnection(connection)
	if err != nil {
		return nil, err
	}
	if err := acquireLibrary(); err != nil {
		return nil, err
	}
	defer lifecycleMu.RUnlock()
	list := native.MaaToolkitBrowserPageListCreate()
	if list == 0 {
		return nil, errors.New("failed to allocate browser page list")
	}
	defer native.MaaToolkitBrowserPageListDestroy(list)
	if !native.MaaToolkitBrowserPageFindAll(raw, list) {
		return nil, errors.New("failed to find browser pages")
	}
	pages := make([]*BrowserPage, native.MaaToolkitBrowserPageListSize(list))
	for i := range pages {
		page := native.MaaToolkitBrowserPageListAt(list, uint64(i))
		if page == 0 {
			return nil, errors.New("failed to read browser page")
		}
		pages[i] = &BrowserPage{
			TargetID: native.MaaToolkitBrowserPageGetTargetId(page),
			Title:    native.MaaToolkitBrowserPageGetTitle(page),
			URL:      native.MaaToolkitBrowserPageGetUrl(page),
		}
	}
	return pages, nil
}
