package maa

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

func TestHandleState_CloseAfterActiveCall(t *testing.T) {
	var destroyed int
	state := newHandleState(123, func(handle uintptr) {
		require.Equal(t, uintptr(123), handle)
		destroyed++
	})
	_, done, err := state.begin()
	require.NoError(t, err)
	require.ErrorIs(t, state.close(), ErrInUse)
	require.NoError(t, state.check())
	require.Zero(t, destroyed)
	done()
	require.NoError(t, state.close())
	require.Equal(t, 1, destroyed)
	require.NoError(t, state.close())
	require.Equal(t, 1, destroyed)
}

func TestHandleState_ConcurrentCloseWaitsForCleanup(t *testing.T) {
	before := liveNativeObjects.Load()
	started := make(chan struct{})
	release := make(chan struct{})
	state := newHandleState(123, func(uintptr) {
		close(started)
		<-release
	})
	first := make(chan error, 1)
	go func() { first <- state.close() }()
	<-started
	second := make(chan error, 1)
	go func() { second <- state.close() }()
	require.Equal(t, before+1, liveNativeObjects.Load())
	select {
	case <-second:
		t.Fatal("repeat close returned before native cleanup completed")
	default:
	}
	close(release)
	require.NoError(t, <-second)
	require.Equal(t, before, liveNativeObjects.Load())
	require.NoError(t, <-first)
}

func TestHandleState_ConcurrentClose(t *testing.T) {
	var destroyed atomic.Int32
	state := newHandleState(123, func(uintptr) { destroyed.Add(1) })
	var callers sync.WaitGroup
	errs := make(chan error, 32)
	for range 32 {
		callers.Add(1)
		go func() {
			defer callers.Done()
			errs <- state.close()
		}()
	}
	callers.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	require.Equal(t, int32(1), destroyed.Load())
}

func TestHandleState_UntracksObservedCompletedJobs(t *testing.T) {
	state := newHandleState(123, func(uintptr) {})
	var firstStatus, secondStatus atomic.Int32
	firstStatus.Store(int32(StatusPending))
	secondStatus.Store(int32(StatusPending))
	state.jobStatus = func(_ uintptr, id int64) Status {
		if id == 1 {
			return Status(firstStatus.Load())
		}
		return Status(secondStatus.Load())
	}
	job := newJob(1,
		func(int64) Status { return Status(firstStatus.Load()) },
		func(int64) Status { return StatusSuccess },
		state,
	)
	require.Equal(t, StatusPending, job.Status())
	require.Len(t, state.jobs, 1)
	firstStatus.Store(int32(StatusSuccess))
	require.Equal(t, StatusSuccess, job.Status())
	require.Empty(t, state.jobs)

	job = newJob(2,
		func(int64) Status { return StatusPending },
		func(int64) Status {
			secondStatus.Store(int32(StatusSuccess))
			return StatusSuccess
		},
		state,
	)
	job.Wait()
	require.Empty(t, state.jobs)
	require.NoError(t, state.close())
}

func TestHandleState_PrunesDiscardedCompletedJobs(t *testing.T) {
	state := newHandleState(123, func(uintptr) {})
	var firstStatus, otherStatus atomic.Int32
	firstStatus.Store(int32(StatusRunning))
	otherStatus.Store(int32(StatusPending))
	state.jobStatus = func(_ uintptr, id int64) Status {
		if id == 1 {
			return Status(firstStatus.Load())
		}
		return Status(otherStatus.Load())
	}
	for id := int64(1); id <= 128; id++ {
		newJob(id, nil, nil, state)
	}
	otherStatus.Store(int32(StatusSuccess))
	require.Eventually(t, func() bool {
		state.mu.Lock()
		defer state.mu.Unlock()
		return len(state.jobs) == 1
	}, 3*time.Second, 10*time.Millisecond)
	state.mu.Lock()
	_, retained := state.jobs[1]
	state.mu.Unlock()
	require.True(t, retained)
	require.ErrorIs(t, state.close(), ErrInUse)
	firstStatus.Store(int32(StatusSuccess))
	require.Eventually(t, func() bool {
		state.mu.Lock()
		defer state.mu.Unlock()
		return len(state.jobs) == 0
	}, 3*time.Second, 10*time.Millisecond)
	require.NoError(t, state.close())
}

func TestHandleState_ExpireWaitsForInFlightCall(t *testing.T) {
	state := newExternalHandleState(123)
	handle, done, err := state.begin()
	require.NoError(t, err)
	require.Equal(t, uintptr(123), handle)

	expired := make(chan struct{})
	go func() {
		state.expire()
		close(expired)
	}()
	require.Never(t, func() bool {
		select {
		case <-expired:
			return true
		default:
			return false
		}
	}, 50*time.Millisecond, 5*time.Millisecond, "expire must wait for the in-flight call")

	done()
	select {
	case <-expired:
	case <-time.After(3 * time.Second):
		t.Fatal("expire did not return after the in-flight call finished")
	}
	_, _, err = state.begin()
	require.ErrorIs(t, err, ErrClosed)
	require.ErrorIs(t, state.check(), ErrClosed)
}

func TestHandleState_ReaperExitsWhenJobsComplete(t *testing.T) {
	state := newHandleState(123, func(uintptr) {})
	state.jobStatus = func(uintptr, int64) Status { return StatusSuccess }
	baseline := runtime.NumGoroutine()
	for id := int64(1); id <= 4; id++ {
		state.trackJob(id)
	}
	require.Eventually(t, func() bool {
		state.mu.Lock()
		defer state.mu.Unlock()
		return len(state.jobs) == 0 && !state.reapingJobs
	}, 3*time.Second, 10*time.Millisecond)
	waitForGoroutinesToSettle(t, baseline)
}

func TestHandleState_ReaperExitsWhenClosed(t *testing.T) {
	state := newHandleState(123, func(uintptr) {})
	state.jobStatus = func(uintptr, int64) Status { return StatusRunning }
	baseline := runtime.NumGoroutine()
	state.trackJob(1)
	require.Eventually(t, func() bool {
		state.mu.Lock()
		defer state.mu.Unlock()
		return state.reapingJobs
	}, 3*time.Second, 10*time.Millisecond)

	// External invalidation closes the state without running cleanup, the
	// same closed flag the reaper checks on its next tick.
	state.expire()
	require.Eventually(t, func() bool {
		state.mu.Lock()
		defer state.mu.Unlock()
		return !state.reapingJobs
	}, 3*time.Second, 10*time.Millisecond)
	waitForGoroutinesToSettle(t, baseline)
}

// waitForGoroutinesToSettle polls in the test goroutine: require.Eventually
// runs its condition on a helper goroutine, which NumGoroutine would count.
func waitForGoroutinesToSettle(t *testing.T, baseline int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for runtime.NumGoroutine() > baseline {
		if time.Now().After(deadline) {
			t.Fatalf("goroutine count did not settle to baseline %d (now %d)", baseline, runtime.NumGoroutine())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestHandleState_RejectsUseAfterClose(t *testing.T) {
	state := newHandleState(123, func(uintptr) {})
	require.NoError(t, state.close())
	_, _, err := state.begin()
	require.ErrorIs(t, err, ErrClosed)
	_, err = state.beginCallback()
	require.ErrorIs(t, err, ErrClosed)
	require.ErrorIs(t, state.check(), ErrClosed)
}

func TestHandleState_AddBindingRejectedAfterClose(t *testing.T) {
	state := newHandleState(123, func(uintptr) {})
	require.NoError(t, state.close())
	_, err := state.addBinding()
	require.ErrorIs(t, err, ErrClosed)
}

func TestTasker_BorrowedBindingsAndRebinding(t *testing.T) {
	res1, err := NewResource()
	require.NoError(t, err)
	res2, err := NewResource()
	require.NoError(t, err)
	ctrl1, err := NewBlankController()
	require.NoError(t, err)
	ctrl2, err := NewBlankController()
	require.NoError(t, err)
	tasker, err := NewTasker()
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, tasker.Destroy())
		require.NoError(t, res1.Destroy())
		require.NoError(t, res2.Destroy())
		require.NoError(t, ctrl1.Destroy())
		require.NoError(t, ctrl2.Destroy())
	})

	require.Nil(t, tasker.GetResource())
	require.Nil(t, tasker.GetController())
	require.NoError(t, tasker.BindResource(res1))
	require.NoError(t, tasker.BindController(ctrl1))
	borrowedRes := tasker.GetResource()
	borrowedCtrl := tasker.GetController()
	require.NotNil(t, borrowedRes)
	require.NotNil(t, borrowedCtrl)
	require.ErrorIs(t, borrowedRes.Destroy(), ErrBorrowed)
	require.ErrorIs(t, borrowedCtrl.Destroy(), ErrBorrowed)
	require.ErrorIs(t, res1.Destroy(), ErrBound)
	require.ErrorIs(t, ctrl1.Destroy(), ErrBound)

	require.NoError(t, tasker.BindResource(res2))
	require.NoError(t, tasker.BindController(ctrl2))
	require.NoError(t, tasker.BindResource(res2))
	require.NoError(t, tasker.BindController(ctrl2))
	require.Equal(t, res2.handle, tasker.GetResource().handle)
	require.Equal(t, ctrl2.handle, tasker.GetController().handle)
	require.ErrorIs(t, res1.Destroy(), ErrBound)
	require.ErrorIs(t, ctrl1.Destroy(), ErrBound)
	require.NoError(t, borrowedRes.state.check())
	require.NoError(t, borrowedCtrl.state.check())
	require.ErrorIs(t, res2.Destroy(), ErrBound)
	require.ErrorIs(t, ctrl2.Destroy(), ErrBound)

	require.NoError(t, tasker.Destroy())
	require.NoError(t, tasker.Destroy())
	require.Nil(t, tasker.GetResource())
	taskJob, err := tasker.PostTask("unused")
	require.ErrorIs(t, err, ErrClosed)
	require.ErrorIs(t, taskJob.Error(), ErrClosed)
	require.NoError(t, res1.Destroy())
	require.NoError(t, ctrl1.Destroy())
	_, err = borrowedRes.GetHash()
	require.ErrorIs(t, err, ErrClosed)
	_, err = borrowedCtrl.GetInfo()
	require.ErrorIs(t, err, ErrClosed)
	require.NoError(t, res2.Destroy())
	require.NoError(t, ctrl2.Destroy())
	require.NoError(t, res2.Destroy())
	require.NoError(t, ctrl2.Destroy())
	bundleJob, err := res2.PostBundle("unused")
	require.ErrorIs(t, err, ErrClosed)
	require.ErrorIs(t, bundleJob.Error(), ErrClosed)
}

func TestTasker_RejectsBindingsWhileRunning(t *testing.T) {
	tasker, err := NewTasker()
	require.NoError(t, err)
	res, err := NewResource()
	require.NoError(t, err)
	ctrl, err := NewBlankController()
	require.NoError(t, err)
	defer func() {
		require.NoError(t, tasker.Destroy())
		require.NoError(t, res.Destroy())
		require.NoError(t, ctrl.Destroy())
	}()

	restoreRunning := replaceNativeForTest(t, &native.MaaTaskerRunning, func(uintptr) bool { return true })
	defer restoreRunning()
	require.ErrorIs(t, tasker.BindResource(res), ErrTaskerRunning)
	require.ErrorIs(t, tasker.BindController(ctrl), ErrTaskerRunning)
	require.Nil(t, tasker.GetResource())
	require.Nil(t, tasker.GetController())
	require.NoError(t, res.state.check())
	require.NoError(t, ctrl.state.check())
}

func TestTasker_PostAndBindDoNotInterleave(t *testing.T) {
	tasker, err := NewTasker()
	require.NoError(t, err)
	res, err := NewResource()
	require.NoError(t, err)
	defer func() {
		require.NoError(t, tasker.Destroy())
		require.NoError(t, res.Destroy())
	}()

	started := make(chan struct{})
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	var running atomic.Bool
	restorePost := replaceNativeForTest(t, &native.MaaTaskerPostTask, func(uintptr, string, string) int64 {
		close(started)
		<-release
		return 0
	})
	defer restorePost()
	restoreRunning := replaceNativeForTest(t, &native.MaaTaskerRunning, func(uintptr) bool { return running.Load() })
	defer restoreRunning()

	posted := make(chan struct{})
	go func() {
		_, _ = tasker.PostTask("entry")
		close(posted)
	}()
	<-started
	bound := make(chan error, 1)
	go func() { bound <- tasker.BindResource(res) }()
	select {
	case <-bound:
		t.Fatal("bind completed while posting was still in progress")
	case <-time.After(20 * time.Millisecond):
	}
	running.Store(true)
	close(release)
	<-posted
	require.ErrorIs(t, <-bound, ErrTaskerRunning)
	require.Nil(t, tasker.GetResource())
}

type destroyOnMarshal struct {
	tasker *Tasker
	err    error
}

func (v *destroyOnMarshal) MarshalJSON() ([]byte, error) {
	v.err = v.tasker.Destroy()
	return []byte(`{}`), nil
}

func TestTasker_DestroyFromMarshalReturnsInUse(t *testing.T) {
	tasker, err := NewTasker()
	require.NoError(t, err)
	replaceNativeForTest(t, &native.MaaTaskerPostTask, func(uintptr, string, string) int64 { return 0 })

	value := &destroyOnMarshal{tasker: tasker}
	taskJob, err := tasker.PostTask("entry", value)
	require.ErrorIs(t, value.err, ErrInUse)
	require.Error(t, err)
	require.True(t, taskJob.Failure())
	require.NoError(t, tasker.Destroy())
}

func TestEventBorrowDoesNotOwnHandle(t *testing.T) {
	res, err := NewResource()
	require.NoError(t, err)
	defer func() { require.NoError(t, res.Destroy()) }()
	var borrowed *Resource
	handleResourceLoading(resourceSinkFunc(func(r *Resource) {
		borrowed = r
	}), res.handle, EventStatusStarting, []byte(`{"res_id":1}`))
	require.NotNil(t, borrowed)
	require.ErrorIs(t, borrowed.Destroy(), ErrBorrowed)
	require.NoError(t, res.Destroy())
	_, err = borrowed.GetHash()
	require.ErrorIs(t, err, ErrClosed)
}

func TestEventCallback_CannotDestroyOwner(t *testing.T) {
	res, err := NewResource()
	require.NoError(t, err)
	var closeErr error
	handleResourceLoading(resourceSinkFunc(func(*Resource) {
		closeErr = res.Destroy()
	}), res.handle, EventStatusStarting, []byte(`{"res_id":1}`))
	require.ErrorIs(t, closeErr, ErrInCallback)
	require.NoError(t, res.Destroy())
}

func TestEventBorrow_ExternalHandleExpires(t *testing.T) {
	var borrowed *Resource
	handleResourceLoading(resourceSinkFunc(func(r *Resource) {
		borrowed = r
	}), 98765, EventStatusStarting, []byte(`{"res_id":1}`))
	require.NotNil(t, borrowed)
	require.ErrorIs(t, borrowed.Destroy(), ErrBorrowed)
	_, err := borrowed.GetHash()
	require.ErrorIs(t, err, ErrClosed)
}

type resourceSinkFunc func(*Resource)

func (f resourceSinkFunc) OnResourceLoading(res *Resource, _ EventStatus, _ ResourceLoadingDetail) {
	f(res)
}

func TestCallbackContextExpires(t *testing.T) {
	var captured *Context
	sink := &contextEventSinkAdapter{
		onNodePipelineNode: func(ctx *Context, _ EventStatus, _ NodePipelineNodeDetail) {
			captured = ctx
		},
	}
	handleNodePipelineNode(sink, 0, EventStatusStarting, []byte(`{}`))
	require.NotNil(t, captured)
	_, err := captured.GetNodeJSON("unused")
	require.ErrorIs(t, err, ErrClosed)
	require.Nil(t, captured.GetTasker())
	require.Nil(t, captured.Clone())
}

func TestCallbackContext_ExternalTaskerAndControllerExpire(t *testing.T) {
	replaceNativeForTest(t, &native.MaaContextGetTasker, func(uintptr) uintptr { return 123 })
	replaceNativeForTest(t, &native.MaaTaskerGetController, func(uintptr) uintptr { return 456 })
	replaceNativeForTest(t, &native.MaaTaskerGetResource, func(uintptr) uintptr { return 457 })
	replaceNativeForTest(t, &native.MaaContextClone, func(uintptr) uintptr { return 790 })

	ctx := newCallbackContext(789)
	clone := ctx.Clone()
	require.NotNil(t, clone)
	tasker := ctx.GetTasker()
	require.NotNil(t, tasker)
	ctrl := tasker.GetController()
	require.NotNil(t, ctrl)
	res := tasker.GetResource()
	require.NotNil(t, res)
	localTasker, err := NewTasker()
	require.NoError(t, err)
	require.ErrorIs(t, localTasker.BindResource(res), ErrBorrowed)
	require.NoError(t, localTasker.Destroy())
	require.ErrorIs(t, tasker.Destroy(), ErrBorrowed)
	require.ErrorIs(t, ctrl.Destroy(), ErrBorrowed)
	require.ErrorIs(t, res.Destroy(), ErrBorrowed)
	require.Zero(t, tasker.AddSink(nil))
	require.Zero(t, ctrl.AddSink(nil))
	require.Zero(t, res.AddSink(nil))
	ctx.invalidate()
	require.False(t, tasker.Initialized())
	_, err = ctrl.GetInfo()
	require.ErrorIs(t, err, ErrClosed)
	_, err = res.GetHash()
	require.ErrorIs(t, err, ErrClosed)
	require.Nil(t, clone.GetTasker())
	require.Nil(t, clone.Clone())
}

func TestCallbackContext_ActiveRunCompletesDuringInvalidation(t *testing.T) {
	tasker, err := NewTasker()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, tasker.Destroy()) })
	started := make(chan struct{})
	release := make(chan struct{})
	replaceNativeForTest(t, &native.MaaContextGetTasker, func(uintptr) uintptr { return tasker.handle })
	replaceNativeForTest(t, &native.MaaContextRunTask, func(uintptr, string, string) int64 {
		close(started)
		<-release
		return 42
	})
	replaceNativeForTest(t, &native.MaaTaskerGetTaskDetail, func(_ uintptr, _ int64, _ uintptr, _ uintptr, size *uint64, _ *int32) bool {
		*size = 0
		return true
	})

	ctx := newCallbackContext(789)
	result := make(chan error, 1)
	go func() {
		_, runErr := ctx.RunTask("entry")
		result <- runErr
	}()
	<-started
	invalidated := make(chan struct{})
	go func() {
		ctx.invalidate()
		close(invalidated)
	}()
	require.Eventually(t, func() bool {
		ctx.state.mu.Lock()
		defer ctx.state.mu.Unlock()
		return ctx.state.closed
	}, time.Second, time.Millisecond)
	close(release)
	require.NoError(t, <-result)
	<-invalidated
	require.Nil(t, ctx.GetTasker())
}

func TestAgentClient_HoldsRegisteredHandles(t *testing.T) {
	res, err := NewResource()
	require.NoError(t, err)
	ctrl, err := NewBlankController()
	require.NoError(t, err)
	tasker, err := NewTasker()
	require.NoError(t, err)
	replaceNativeForTest(t, &native.MaaAgentClientDestroy, func(uintptr) {})
	replaceNativeForTest(t, &native.MaaAgentClientBindResource, func(uintptr, uintptr) bool { return true })
	replaceNativeForTest(t, &native.MaaAgentClientRegisterResourceSink, func(uintptr, uintptr) bool { return true })
	replaceNativeForTest(t, &native.MaaAgentClientRegisterControllerSink, func(uintptr, uintptr) bool { return true })
	replaceNativeForTest(t, &native.MaaAgentClientRegisterTaskerSink, func(uintptr, uintptr) bool { return true })
	client := newAgentClientByHandle(123)
	t.Cleanup(func() {
		require.NoError(t, client.Destroy())
		require.NoError(t, tasker.Destroy())
		require.NoError(t, ctrl.Destroy())
		require.NoError(t, res.Destroy())
	})

	require.NoError(t, client.BindResource(res))
	require.NoError(t, client.RegisterResourceSink(res))
	require.NoError(t, client.RegisterControllerSink(*ctrl))
	require.NoError(t, client.RegisterTaskerSink(*tasker))
	require.ErrorIs(t, res.Destroy(), ErrBound)
	require.ErrorIs(t, ctrl.Destroy(), ErrBound)
	require.ErrorIs(t, tasker.Destroy(), ErrBound)
	require.NoError(t, client.Destroy())
	require.NoError(t, client.Destroy())
	require.NoError(t, tasker.Destroy())
	require.NoError(t, ctrl.Destroy())
	require.NoError(t, res.Destroy())
}

func TestAgentClient_DestroyReportsActiveCall(t *testing.T) {
	var destroyed int
	replaceNativeForTest(t, &native.MaaAgentClientDestroy, func(uintptr) { destroyed++ })
	client := newAgentClientByHandle(123)
	_, done, err := client.state.begin()
	require.NoError(t, err)
	require.ErrorIs(t, client.Destroy(), ErrInUse)
	require.Zero(t, destroyed)
	done()
	require.NoError(t, client.Destroy())
	require.NoError(t, client.Destroy())
	require.Equal(t, 1, destroyed)
}

func TestBorrowedBoundary_LocalCallbackResourceView(t *testing.T) {
	res := createResource(t)
	t.Cleanup(func() { require.NoError(t, res.Destroy()) })

	var borrowed *Resource
	handleResourceLoading(resourceSinkFunc(func(r *Resource) {
		borrowed = r
	}), res.handle, EventStatusStarting, []byte(`{"res_id":1}`))
	require.NotNil(t, borrowed)
	require.NotSame(t, res, borrowed)
	require.Same(t, res.state, borrowed.state, "a local view shares the owner's state")

	var hashCalls atomic.Int64
	replaceNativeForTest(t, &native.MaaResourceGetHash, func(uintptr, uintptr) bool {
		hashCalls.Add(1)
		return true
	})

	require.ErrorIs(t, borrowed.Destroy(), ErrBorrowed)
	_, err := borrowed.GetHash()
	require.NoError(t, err, "a rejected Destroy must not invalidate the borrowed view")
	require.EqualValues(t, 1, hashCalls.Load())

	require.NoError(t, res.Destroy())
	_, err = borrowed.GetHash()
	require.ErrorIs(t, err, ErrClosed)
	require.EqualValues(t, 1, hashCalls.Load(), "a view closed with its owner must not reach native code")
}

func TestBorrowedBoundary_ContextBackedViewsExpire(t *testing.T) {
	var nativeCalls atomic.Int64
	count := func() { nativeCalls.Add(1) }

	replaceNativeForTest(t, &native.MaaContextGetTasker, func(uintptr) uintptr {
		count()
		return 123
	})
	replaceNativeForTest(t, &native.MaaContextClone, func(uintptr) uintptr {
		count()
		return 790
	})
	replaceNativeForTest(t, &native.MaaTaskerGetController, func(uintptr) uintptr {
		count()
		return 456
	})
	replaceNativeForTest(t, &native.MaaTaskerGetResource, func(uintptr) uintptr {
		count()
		return 457
	})
	replaceNativeForTest(t, &native.MaaTaskerInited, func(uintptr) bool {
		count()
		return true
	})
	replaceNativeForTest(t, &native.MaaTaskerGetTaskDetail, func(uintptr, int64, uintptr, uintptr, *uint64, *int32) bool {
		count()
		return true
	})
	replaceNativeForTest(t, &native.MaaControllerConnected, func(uintptr) bool {
		count()
		return true
	})
	replaceNativeForTest(t, &native.MaaControllerGetInfo, func(uintptr, uintptr) bool {
		count()
		return true
	})
	replaceNativeForTest(t, &native.MaaResourceGetHash, func(uintptr, uintptr) bool {
		count()
		return true
	})
	replaceNativeForTest(t, &native.MaaContextGetNodeData, func(uintptr, string, uintptr) bool {
		count()
		return true
	})

	ctx := newCallbackContext(789)
	require.NotNil(t, ctx)
	clone := ctx.Clone()
	require.NotNil(t, clone)
	tasker := ctx.GetTasker()
	require.NotNil(t, tasker)
	controller := tasker.GetController()
	require.NotNil(t, controller)
	resource := tasker.GetResource()
	require.NotNil(t, resource)

	before := nativeCalls.Load()
	require.EqualValues(t, 5, before, "view lookup must use the callback scope")

	ctx.invalidate()

	// Representative public methods report ErrClosed / false / nil after the
	// callback scope closes, and none of them may invoke native code.
	require.False(t, tasker.Initialized())
	detail, err := tasker.GetTaskDetail(7)
	require.Nil(t, detail)
	require.ErrorIs(t, err, ErrClosed)
	require.False(t, controller.Connected())
	_, err = controller.GetInfo()
	require.ErrorIs(t, err, ErrClosed)
	_, err = resource.GetHash()
	require.ErrorIs(t, err, ErrClosed)
	_, err = clone.GetNodeJSON("node")
	require.ErrorIs(t, err, ErrClosed)
	require.Nil(t, clone.Clone())
	require.Nil(t, clone.GetTasker())
	require.Nil(t, ctx.GetTasker())
	require.Nil(t, tasker.GetController())
	require.Nil(t, tasker.GetResource())
	require.Equal(t, before, nativeCalls.Load(), "invalidated views must not reach native code")
}

func TestResourceAndController_DestroyRejectsActiveJob(t *testing.T) {
	for _, tc := range []struct {
		name     string
		terminal Status
		setup    func(*testing.T) (func() error, func(Status))
	}{
		{
			name:     "ResourcePending",
			terminal: StatusSuccess,
			setup: func(t *testing.T) (func() error, func(Status)) {
				res, err := NewResource()
				require.NoError(t, err)
				var status atomic.Int32
				status.Store(int32(StatusPending))
				replaceNativeForTest(t, &native.MaaResourcePostBundle, func(uintptr, string) int64 { return 43 })
				replaceNativeForTest(t, &native.MaaResourceStatus, func(uintptr, int64) int32 { return status.Load() })

				job, err := res.PostBundle("unused")
				require.NoError(t, err)
				require.NoError(t, job.Error())
				return res.Destroy, func(s Status) { status.Store(int32(s)) }
			},
		},
		{
			name:     "ControllerRunning",
			terminal: StatusFailure,
			setup: func(t *testing.T) (func() error, func(Status)) {
				ctrl, err := NewBlankController()
				require.NoError(t, err)
				var status atomic.Int32
				status.Store(int32(StatusRunning))
				replaceNativeForTest(t, &native.MaaControllerPostConnection, func(uintptr) int64 { return 44 })
				replaceNativeForTest(t, &native.MaaControllerStatus, func(uintptr, int64) int32 { return status.Load() })

				job, err := ctrl.PostConnect()
				require.NoError(t, err)
				require.NoError(t, job.Error())
				return ctrl.Destroy, func(s Status) { status.Store(int32(s)) }
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			destroy, setStatus := tc.setup(t)
			require.ErrorIs(t, destroy(), ErrInUse)
			setStatus(tc.terminal)
			require.NoError(t, destroy())
		})
	}
}
