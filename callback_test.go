package maa

import (
	"sync/atomic"
	"testing"
	"unsafe"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/store"
	"github.com/stretchr/testify/require"
)

type cleanupCallbackController struct {
	BlankController
	keyUp   func() bool
	touchUp func() bool
	click   func() bool
}

func (c *cleanupCallbackController) KeyUp(int32) bool        { return c.keyUp() }
func (c *cleanupCallbackController) Click(int32, int32) bool { return c.click() }
func (c *cleanupCallbackController) TouchUp(contact int32) bool {
	if c.touchUp != nil {
		return c.touchUp()
	}
	return c.BlankController.TouchUp(contact)
}

func TestCustomController_CallbackLifetimeAndCleanup(t *testing.T) {
	var id uintptr
	replaceNativeForTest(t, &native.MaaCustomControllerCreateV2, func(_ unsafe.Pointer, arg uintptr, _ uint32, _ uint64) uintptr { id = arg; return 876545 })
	var owner *Controller
	var cleanupCalls atomic.Int32
	var destroyErr error
	entered, release := make(chan struct{}), make(chan struct{})
	unblock := jobConcurrencyRelease(release)
	defer unblock()
	impl := &cleanupCallbackController{
		keyUp: func() bool {
			cleanupCalls.Add(1)
			destroyErr = owner.Destroy()
			return true
		},
		click: func() bool { close(entered); <-release; return true },
	}
	replaceNativeForTest(t, &native.MaaControllerDestroy, func(uintptr) { _KeyUp(1, id) })
	var err error
	owner, err = NewCustomController(impl)
	require.NoError(t, err)
	called := make(chan uintptr, 1)
	go func() { called <- _ClickAgent(0, 0, id) }()
	jobConcurrencyAwait(t, entered)
	require.ErrorIs(t, owner.Destroy(), ErrInCallback)
	unblock()
	require.EqualValues(t, 1, jobConcurrencyAwait(t, called))
	require.NoError(t, owner.Destroy())
	require.ErrorIs(t, destroyErr, ErrInCallback)
	require.EqualValues(t, 1, cleanupCalls.Load())
	_KeyUp(1, id)
	require.EqualValues(t, 1, cleanupCalls.Load(), "no callbacks after successful destruction")
	require.NoError(t, owner.Destroy())
}

func TestCustomController_CleanupRejectsOrdinaryCallbacks(t *testing.T) {
	var id uintptr
	replaceNativeForTest(t, &native.MaaCustomControllerCreateV2, func(_ unsafe.Pointer, arg uintptr, _ uint32, _ uint64) uintptr { id = arg; return 876546 })
	var owner *Controller
	var clickCalls, keyUpCalls, touchUpCalls int
	var keyUpDestroyErr, touchUpDestroyErr error
	impl := &cleanupCallbackController{
		click: func() bool { clickCalls++; return true },
		keyUp: func() bool {
			keyUpCalls++
			keyUpDestroyErr = owner.Destroy()
			return true
		},
		touchUp: func() bool {
			touchUpCalls++
			touchUpDestroyErr = owner.Destroy()
			return true
		},
	}
	var clickResult, keyUpResult, touchUpResult uintptr
	replaceNativeForTest(t, &native.MaaControllerDestroy, func(uintptr) {
		clickResult = _ClickAgent(0, 0, id)
		keyUpResult = _KeyUp(1, id)
		touchUpResult = _TouchUpAgent(0, id)
	})
	var err error
	owner, err = NewCustomController(impl)
	require.NoError(t, err)
	require.NoError(t, owner.Destroy())
	require.Zero(t, clickResult)
	require.Zero(t, clickCalls, "ordinary callbacks must not run during cleanup")
	require.EqualValues(t, 1, keyUpResult)
	require.EqualValues(t, 1, touchUpResult)
	require.ErrorIs(t, keyUpDestroyErr, ErrInCallback)
	require.ErrorIs(t, touchUpDestroyErr, ErrInCallback)
	require.Zero(t, _KeyUp(1, id))
	require.Zero(t, _TouchUpAgent(0, id))
	require.Equal(t, 1, keyUpCalls)
	require.Equal(t, 1, touchUpCalls)
}

func TestCustomController_CleanupDrainsAdmittedCallbacks(t *testing.T) {
	var id uintptr
	replaceNativeForTest(t, &native.MaaCustomControllerCreateV2, func(_ unsafe.Pointer, arg uintptr, _ uint32, _ uint64) uintptr { id = arg; return 876547 })
	keyUpEntered, touchUpEntered := make(chan struct{}), make(chan struct{})
	releaseKeyUp, releaseTouchUp := make(chan struct{}), make(chan struct{})
	unblockKeyUp, unblockTouchUp := jobConcurrencyRelease(releaseKeyUp), jobConcurrencyRelease(releaseTouchUp)
	defer unblockKeyUp()
	defer unblockTouchUp()
	impl := &cleanupCallbackController{
		keyUp:   func() bool { close(keyUpEntered); <-releaseKeyUp; return true },
		touchUp: func() bool { close(touchUpEntered); <-releaseTouchUp; return true },
	}
	keyUpDone, touchUpDone := make(chan uintptr, 1), make(chan uintptr, 1)
	keyUpExited, touchUpExited := make(chan struct{}), make(chan struct{})
	replaceNativeForTest(t, &native.MaaControllerDestroy, func(uintptr) {
		go func() {
			defer close(keyUpExited)
			keyUpDone <- _KeyUp(1, id)
		}()
		go func() {
			defer close(touchUpExited)
			touchUpDone <- _TouchUpAgent(0, id)
		}()
		select {
		case <-keyUpEntered:
		case <-keyUpExited:
		}
		select {
		case <-touchUpEntered:
		case <-touchUpExited:
		}
		// Return with both callbacks admitted and still running.
	})
	liveBefore := liveNativeObjects.Load()
	owner, err := NewCustomController(impl)
	require.NoError(t, err)
	destroyDone := make(chan error, 1)
	destroyExited := make(chan struct{})
	go func() {
		defer close(destroyExited)
		destroyDone <- owner.Destroy()
	}()
	t.Cleanup(func() {
		unblockKeyUp()
		unblockTouchUp()
		jobConcurrencyAwait(t, keyUpExited)
		jobConcurrencyAwait(t, touchUpExited)
		jobConcurrencyAwait(t, destroyExited)
	})
	jobConcurrencyAwait(t, keyUpEntered)
	jobConcurrencyAwait(t, touchUpEntered)
	require.Eventually(t, func() bool {
		owner.state.mu.Lock()
		defer owner.state.mu.Unlock()
		return !owner.state.cleaning
	}, jobConcurrencyTimeout, jobReapInterval/10, "cleanup must close callback admission before draining")
	// A callback that already copied its registry entry must also be rejected.
	done, err := owner.state.beginCallbackScope(true)
	if done != nil {
		done()
	}
	require.ErrorIs(t, err, ErrClosed)
	assertCleanupPending := func() {
		t.Helper()
		select {
		case <-owner.state.cleanupDone:
			t.Fatal("cleanup completed while an admitted callback was running")
		default:
		}
		select {
		case err := <-destroyDone:
			t.Fatalf("Destroy returned before callbacks finished: %v", err)
		default:
		}
		require.Equal(t, liveBefore+1, liveNativeObjects.Load())
	}
	assertCleanupPending()
	unblockKeyUp()
	require.EqualValues(t, 1, jobConcurrencyAwait(t, keyUpDone))
	assertCleanupPending()
	unblockTouchUp()
	require.EqualValues(t, 1, jobConcurrencyAwait(t, touchUpDone))
	require.NoError(t, jobConcurrencyAwait(t, destroyDone))
	jobConcurrencyAwait(t, owner.state.cleanupDone)
	require.Equal(t, liveBefore, liveNativeObjects.Load())
	owner.state.mu.Lock()
	active, callbacks := owner.state.active, owner.state.callbacks
	owner.state.mu.Unlock()
	require.Zero(t, active)
	require.Zero(t, callbacks)
	require.NoError(t, owner.Destroy())
}

func TestTasker_StopDuringCustomControllerCallback(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	unblock := jobConcurrencyRelease(release)
	defer unblock()
	ctrl, err := NewCustomController(&cleanupCallbackController{
		click: func() bool { close(entered); <-release; return true },
	})
	require.NoError(t, err)
	res, err := NewResource()
	require.NoError(t, err)
	tasker, err := NewTasker()
	require.NoError(t, err)
	t.Cleanup(func() {
		unblock()
		require.Eventually(t, func() bool { return tasker.Destroy() == nil }, jobConcurrencyTimeout, jobReapInterval/10)
		require.Eventually(t, func() bool { return ctrl.Destroy() == nil }, jobConcurrencyTimeout, jobReapInterval/10)
		require.NoError(t, res.Destroy())
	})
	connect, err := ctrl.PostConnect()
	require.NoError(t, err)
	require.True(t, connect.Wait().Success())
	require.NoError(t, tasker.BindResource(res))
	require.NoError(t, tasker.BindController(ctrl))
	click, err := ctrl.PostClick(0, 0)
	require.NoError(t, err)
	jobConcurrencyAwait(t, entered)
	stop, err := tasker.PostStop()
	require.NoError(t, err)
	require.True(t, stop.Wait().Success())
	// Stop invalidates the action ID before the blocked callback returns.
	require.Equal(t, StatusInvalid, click.Wait().Status())
	require.Eventually(t, func() bool { return tasker.Destroy() == nil }, jobConcurrencyTimeout, jobReapInterval/10)
	require.ErrorIs(t, ctrl.Destroy(), ErrInCallback)
	unblock()
	// The custom call may finish before the native process publishes completion.
	require.Eventually(t, func() bool { return ctrl.Destroy() == nil }, jobConcurrencyTimeout, jobReapInterval/10)
	require.NoError(t, res.Destroy())
}

func TestTasker_DestroyRejectsPendingJobDuringCallbackSetup(t *testing.T) {
	tasker, err := NewTasker()
	require.NoError(t, err)

	var status atomic.Int32
	status.Store(int32(StatusRunning))
	lookupStarted := make(chan struct{})
	finishLookup := make(chan struct{})
	replaceNativeForTest(t, &native.MaaTaskerPostTask, func(uintptr, string, string) int64 { return 42 })
	replaceNativeForTest(t, &native.MaaTaskerStatus, func(uintptr, int64) int32 { return status.Load() })
	replaceNativeForTest(t, &native.MaaContextGetTasker, func(uintptr) uintptr {
		close(lookupStarted)
		<-finishLookup
		return tasker.handle
	})

	job, err := tasker.PostTask("entry")
	require.NoError(t, err)
	require.NoError(t, job.Error())
	callback := make(chan *Context, 1)
	go func() { callback <- newCallbackContext(123) }()
	<-lookupStarted
	firstClose := tasker.Destroy()
	close(finishLookup)
	ctx := <-callback
	callbackClose := tasker.Destroy()
	if ctx != nil {
		ctx.invalidate()
	}
	status.Store(int32(StatusSuccess))
	finalClose := tasker.Destroy()

	require.ErrorIs(t, firstClose, ErrInUse)
	require.NotNil(t, ctx)
	require.ErrorIs(t, callbackClose, ErrInCallback)
	require.NoError(t, finalClose)
}

func TestCallbackPaths_RejectUnavailableTasker(t *testing.T) {
	t.Run("ClosedTaskerDuringSetup", func(t *testing.T) {
		state := &taskerState{handleState: newHandleState(45, nil)}
		taskerStates.Store(uintptr(45), state)
		defer taskerStates.Delete(uintptr(45))
		require.NoError(t, state.close())
		replaceNativeForTest(t, &native.MaaContextGetTasker, func(uintptr) uintptr { return 45 })

		require.Nil(t, newCallbackContext(123))
	})

	t.Run("CustomActionWithoutTasker", func(t *testing.T) {
		id, err := registerCustomAction(CustomActionFunc(func(*Context, *CustomActionArg) bool {
			t.Fatal("custom action ran without a tasker")
			return true
		}))
		require.NoError(t, err)
		defer unregisterCustomAction(id)
		replaceNativeForTest(t, &native.MaaContextGetTasker, func(uintptr) uintptr { return 0 })

		defer func() {
			if recovered := recover(); recovered != nil {
				t.Errorf("custom action panicked with a nil tasker: %v", recovered)
			}
		}()
		require.Zero(t, _MaaCustomActionCallbackAgent(123, 1, nil, nil, nil, 7, 0, uintptr(id)))
	})
}

func TestInstanceSinks_FailureRollsBack(t *testing.T) {
	res, err := NewResource()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, res.Destroy()) })
	ctrl, err := NewBlankController()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, ctrl.Destroy()) })
	tasker, err := NewTasker()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, tasker.Destroy()) })
	for _, tc := range []struct {
		name   string
		target *func(uintptr, native.MaaEventCallback, uintptr) int64
		add    func() int64
	}{
		{"Resource", &native.MaaResourceAddSink, func() int64 { return res.AddSink(nil) }},
		{"Controller", &native.MaaControllerAddSink, func() int64 { return ctrl.AddSink(nil) }},
		{"Tasker", &native.MaaTaskerAddSink, func() int64 { return tasker.AddSink(nil) }},
		{"Context", &native.MaaTaskerAddContextSink, func() int64 { return tasker.AddContextSink(nil) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := eventCallbackCount()
			calls := 0
			replaceNativeForTest(t, tc.target, func(uintptr, native.MaaEventCallback, uintptr) int64 { calls++; return 0 })
			for range 2 {
				require.Zero(t, tc.add())
			}
			require.Equal(t, 2, calls)
			require.Equal(t, before, eventCallbackCount())
		})
	}
	store.ResStore.Update(res.handle, func(v *store.ResStoreValue) { require.Empty(t, v.SinkIDToEventCallbackID) })
	store.CtrlStore.Update(ctrl.handle, func(v *store.CtrlStoreValue) { require.Empty(t, v.SinkIDToEventCallbackID) })
	store.TaskerStore.Update(tasker.handle, func(v *store.TaskerStoreValue) {
		require.Empty(t, v.SinkIDToEventCallbackID)
		require.Empty(t, v.ContextSinkIDToEventCallbackID)
	})
}

func TestEventCallback_ClosedOwnerRejectsLateDispatch(t *testing.T) {
	state := newExternalHandleState(789)
	calls := 0
	id := registerEventCallback(resourceSinkFunc(func(*Resource) { calls++ }), state)
	defer unregisterEventCallback(id)
	require.NoError(t, state.close())
	message := append([]byte(EventResourceLoading.Starting()), 0)
	details := []byte("{}\x00")
	_MaaEventCallbackAgent(789, &message[0], &details[0], uintptr(id))
	require.Zero(t, calls)
}
