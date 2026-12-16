package maa

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

func TestToolkit_PortalHelperBoundary(t *testing.T) {
	var createCalls, destroyCalls, otherCalls atomic.Int64
	count := func() { otherCalls.Add(1) }

	// A fake create/destroy pair keeps the helper owned by the test while
	// every other native portal entry point is replaced by a call counter.
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperCreate, func() uintptr {
		createCalls.Add(1)
		return 42
	})
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperDestroy, func(uintptr) {
		destroyCalls.Add(1)
	})
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperOpenStream, func(uintptr) bool {
		count()
		return true
	})
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperGetPersist, func(uintptr) bool {
		count()
		return true
	})
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperSetPersist, func(uintptr, bool) {
		count()
	})
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperGetPipeWireFD, func(uintptr) int32 {
		count()
		return 17
	})
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperGetPipeWireNodeID, func(uintptr) uint32 {
		count()
		return 23
	})
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperGetRestoreToken, func(uintptr) string {
		count()
		return "token"
	})
	replaceNativeForTest(t, &native.MaaToolkitPortalHelperSetRestoreToken, func(uintptr, string) {
		count()
	})

	before := liveNativeObjects.Load()
	helper, err := NewPortalHelper()
	require.NoError(t, err)
	require.NotNil(t, helper)
	require.EqualValues(t, 1, createCalls.Load())
	require.Equal(t, before+1, liveNativeObjects.Load())

	helper.Destroy()
	require.EqualValues(t, 1, destroyCalls.Load())
	require.Equal(t, before, liveNativeObjects.Load())

	for _, tc := range []struct {
		name   string
		helper *PortalHelper
	}{
		{name: "destroyed", helper: helper},
		{name: "nil"},
		{name: "zero value", helper: &PortalHelper{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Error(t, tc.helper.OpenStream())
			require.False(t, tc.helper.Persist())
			require.Equal(t, -1, tc.helper.PipeWireFD())
			require.Zero(t, tc.helper.PipeWireNodeID())
			require.Empty(t, tc.helper.RestoreToken())
			tc.helper.SetPersist(true)
			tc.helper.SetRestoreToken("restored-token")
			tc.helper.Destroy()
			require.Zero(t, otherCalls.Load(), "closed helpers must not reach native code")
			require.EqualValues(t, 1, destroyCalls.Load(), "Destroy after closure must not destroy again")
		})
	}

	require.Zero(t, otherCalls.Load(), "closed helpers must not reach native code")
	require.EqualValues(t, 1, createCalls.Load())
	require.EqualValues(t, 1, destroyCalls.Load())
	require.Equal(t, before, liveNativeObjects.Load())
}

func TestToolkit_PortalHelper(t *testing.T) {
	create := native.MaaToolkitPortalHelperCreate
	destroy := native.MaaToolkitPortalHelperDestroy
	openStream := native.MaaToolkitPortalHelperOpenStream
	getPersist := native.MaaToolkitPortalHelperGetPersist
	setPersist := native.MaaToolkitPortalHelperSetPersist
	getFD := native.MaaToolkitPortalHelperGetPipeWireFD
	getNodeID := native.MaaToolkitPortalHelperGetPipeWireNodeID
	getToken := native.MaaToolkitPortalHelperGetRestoreToken
	setToken := native.MaaToolkitPortalHelperSetRestoreToken
	t.Cleanup(func() {
		native.MaaToolkitPortalHelperCreate = create
		native.MaaToolkitPortalHelperDestroy = destroy
		native.MaaToolkitPortalHelperOpenStream = openStream
		native.MaaToolkitPortalHelperGetPersist = getPersist
		native.MaaToolkitPortalHelperSetPersist = setPersist
		native.MaaToolkitPortalHelperGetPipeWireFD = getFD
		native.MaaToolkitPortalHelperGetPipeWireNodeID = getNodeID
		native.MaaToolkitPortalHelperGetRestoreToken = getToken
		native.MaaToolkitPortalHelperSetRestoreToken = setToken
	})

	destroyed := 0
	persist := false
	token := ""
	native.MaaToolkitPortalHelperCreate = func() uintptr { return 42 }
	native.MaaToolkitPortalHelperDestroy = func(handle uintptr) {
		require.Equal(t, uintptr(42), handle)
		destroyed++
	}
	native.MaaToolkitPortalHelperOpenStream = func(handle uintptr) bool { return handle == 42 }
	native.MaaToolkitPortalHelperGetPersist = func(uintptr) bool { return persist }
	native.MaaToolkitPortalHelperSetPersist = func(_ uintptr, enable bool) { persist = enable }
	native.MaaToolkitPortalHelperGetPipeWireFD = func(uintptr) int32 { return 17 }
	native.MaaToolkitPortalHelperGetPipeWireNodeID = func(uintptr) uint32 { return 23 }
	native.MaaToolkitPortalHelperGetRestoreToken = func(uintptr) string { return token }
	native.MaaToolkitPortalHelperSetRestoreToken = func(_ uintptr, value string) { token = value }

	helper, err := NewPortalHelper()
	require.NoError(t, err)
	helper.SetPersist(true)
	require.True(t, helper.Persist())
	helper.SetRestoreToken("saved-token")
	require.Equal(t, "saved-token", helper.RestoreToken())
	require.NoError(t, helper.OpenStream())
	require.Equal(t, 17, helper.PipeWireFD())
	require.Equal(t, uint32(23), helper.PipeWireNodeID())
	helper.Destroy()
	helper.Destroy()
	require.Equal(t, 1, destroyed)
	require.Error(t, helper.OpenStream())

	native.MaaToolkitPortalHelperCreate = func() uintptr { return 0 }
	helper, err = NewPortalHelper()
	require.Error(t, err)
	require.Nil(t, helper)
}

func TestToolkit_PortalHelperConcurrentDestroy(t *testing.T) {
	create, destroy := native.MaaToolkitPortalHelperCreate, native.MaaToolkitPortalHelperDestroy
	t.Cleanup(func() {
		native.MaaToolkitPortalHelperCreate = create
		native.MaaToolkitPortalHelperDestroy = destroy
	})

	native.MaaToolkitPortalHelperCreate = func() uintptr { return 42 }
	entered := make(chan uintptr, 2)
	releaseDestroy := make(chan struct{})
	native.MaaToolkitPortalHelperDestroy = func(handle uintptr) {
		entered <- handle
		<-releaseDestroy
	}

	before := liveNativeObjects.Load()
	helper, err := NewPortalHelper()
	require.NoError(t, err)
	done := make(chan struct{}, 2)
	go func() {
		helper.Destroy()
		done <- struct{}{}
	}()
	require.Equal(t, uintptr(42), <-entered)

	secondStarted := make(chan struct{})
	go func() {
		close(secondStarted)
		helper.Destroy()
		done <- struct{}{}
	}()
	<-secondStarted
	select {
	case handle := <-entered:
		close(releaseDestroy)
		<-done
		<-done
		t.Fatalf("native destroy called twice for handle %d", handle)
	case <-time.After(25 * time.Millisecond):
	}
	close(releaseDestroy)
	<-done
	<-done
	require.Empty(t, entered)
	require.Equal(t, before, liveNativeObjects.Load())
}
