package maa

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

func TestStoppedTaskReportsCancelled(t *testing.T) {
	ctrl := createBlankController(t)
	t.Cleanup(func() {
		// PostStop also stops the controller worker. Destroy may first enqueue
		// an inactive action to establish that worker has drained.
		require.Eventually(t, func() bool {
			err := ctrl.Destroy()
			if errors.Is(err, ErrInUse) {
				return false
			}
			require.NoError(t, err)
			return true
		}, jobConcurrencyTimeout, time.Millisecond)
	})
	conn, err := ctrl.PostConnect()
	require.NoError(t, err)
	require.True(t, conn.Wait().Success())
	res := createResource(t)
	t.Cleanup(func() { require.NoError(t, res.Destroy()) })
	tasker := createTasker(t)
	t.Cleanup(func() { require.NoError(t, tasker.Destroy()) })
	taskerBind(t, tasker, ctrl, res)
	started := make(chan struct{})
	release := make(chan struct{})
	unblock := jobConcurrencyRelease(release)
	defer unblock()
	require.NoError(t, res.RegisterCustomAction("Hold", CustomActionFunc(func(*Context, *CustomActionArg) bool {
		close(started)
		<-release
		return true
	})))
	terminal := make(chan TaskerTaskDetail, 2)
	require.NotZero(t, tasker.OnTaskerTask(func(_ EventStatus, detail TaskerTaskDetail) {
		if detail.Entry == "Hold" && detail.Status.Done() {
			terminal <- detail
		}
	}))
	pipeline := NewPipeline()
	pipeline.AddNode(NewNode("Hold").SetAction(ActCustom(CustomActionParam{CustomAction: "Hold"})))
	running, err := tasker.PostTask("Hold", pipeline)
	require.NoError(t, err)
	jobConcurrencyAwait(t, started)
	queued, err := tasker.PostTask("Hold", pipeline)
	require.NoError(t, err)
	stop, err := tasker.PostStop()
	require.NoError(t, err)
	unblock()
	require.True(t, stop.Wait().Success())
	for _, job := range []*TaskJob{running, queued} {
		require.True(t, job.Wait().Cancelled())
		require.True(t, job.Done())
		require.False(t, job.Failure())
		require.Equal(t, "cancelled", job.Status().String())
		detail, err := job.GetDetail()
		require.NoError(t, err)
		require.Equal(t, StatusCancelled, detail.Status)
		event := jobConcurrencyAwait(t, terminal)
		require.EqualValues(t, detail.ID, event.TaskID)
		require.Equal(t, StatusCancelled, event.Status)
		require.Equal(t, "cancelled", event.Reason)
	}
}

func TestCompletedResourceLoadDiagnostics(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()
	missing := filepath.Join(t.TempDir(), "absent")
	job, err := res.PostBundle(missing)
	require.NoError(t, err)
	require.True(t, job.Wait().Failure())
	detail, err := res.GetLoadDetail(job.ID())
	require.NoError(t, err)
	require.EqualValues(t, job.ID(), detail.ResID)
	require.Equal(t, StatusFailure, detail.Status)
	require.Len(t, detail.Errors, 1)
	require.Equal(t, "path_not_found", detail.Errors[0]["code"])
	file, ok := detail.Errors[0]["file"].(string)
	require.True(t, ok)
	require.Equal(t, missing, filepath.FromSlash(file))
	require.NoError(t, res.Clear())
	_, err = res.GetLoadDetail(job.ID())
	require.Error(t, err)
}

func TestRuntimeObservation(t *testing.T) {
	_, tasker := bindTaskerWithBlankControllerForTest(t)
	transitions := make(chan NodeTransitionDetail, 1)
	require.NotZero(t, tasker.OnNodeTransitionInContext(func(_ *Context, detail NodeTransitionDetail) { transitions <- detail }))
	require.NoError(t, SetCaptureConfig(true))
	t.Cleanup(func() { require.NoError(t, SetCaptureConfig(false)) })
	recognitions := make(chan NodeRecognitionDetail, 1)
	require.NotZero(t, tasker.OnNodeRecognitionInContext(func(_ *Context, status EventStatus, detail NodeRecognitionDetail) {
		if status == EventStatusSucceeded {
			recognitions <- detail
		}
	}))
	pipeline := NewPipeline()
	pipeline.AddNode(NewNode("Entry").SetAction(ActDoNothing()))
	job, err := tasker.PostTask("Entry", pipeline)
	require.NoError(t, err)
	require.True(t, job.Wait().Success())
	transition := jobConcurrencyAwait(t, transitions)
	require.Equal(t, "entry", transition.Reason)
	require.Zero(t, transition.FromNodeID)
	require.NotZero(t, transition.ToNodeID)
	require.Equal(t, "Entry", transition.To)
	reco := jobConcurrencyAwait(t, recognitions)
	require.Equal(t, transition.ContextID, reco.ContextID)
	require.NotZero(t, reco.ContextID)
	require.NotEmpty(t, reco.Pipeline)
	require.NotEmpty(t, reco.RecognitionDetails)
	status, err := tasker.GetRecognitionImageStatus(int64(reco.RecognitionID))
	require.NoError(t, err)
	require.NotEmpty(t, status)
	require.NoError(t, tasker.ClearCache())
	_, err = tasker.GetRecognitionImageStatus(int64(reco.RecognitionID))
	require.Error(t, err)
}

func TestContextTaskCorrelation(t *testing.T) {
	res, tasker := bindTaskerWithBlankControllerForTest(t)
	events := make(chan ContextTaskDetail, 2)
	require.NotZero(t, tasker.OnContextTask(func(_ *Context, _ EventStatus, detail ContextTaskDetail) {
		events <- detail
	}))
	require.NoError(t, res.RegisterCustomAction("RunChild", CustomActionFunc(func(ctx *Context, _ *CustomActionArg) bool {
		detail, err := ctx.RunTask("Child")
		return err == nil && detail.Status.Success()
	})))
	pipeline := NewPipeline()
	pipeline.AddNode(NewNode("Parent").SetAction(ActCustom(CustomActionParam{CustomAction: "RunChild"})))
	pipeline.AddNode(NewNode("Child").SetAction(ActDoNothing()))
	job, err := tasker.PostTask("Parent", pipeline)
	require.NoError(t, err)
	require.True(t, job.Wait().Success())
	parent, err := job.GetDetail()
	require.NoError(t, err)
	start := jobConcurrencyAwait(t, events)
	end := jobConcurrencyAwait(t, events)
	require.Equal(t, "Child", start.Entry)
	require.Equal(t, parent.ID, start.ParentTaskID)
	require.NotEqual(t, start.TaskID, parent.ID)
	require.Equal(t, start.TaskID, end.TaskID)
	require.Equal(t, start.ContextID, end.ContextID)
	require.NotNil(t, start.Parent)
	require.Equal(t, "action", start.Parent.Kind)
	require.NotZero(t, start.Parent.ID)
	require.NotEmpty(t, end.Reason)
}

func TestV6EventSuffix(t *testing.T) {
	name, status := parseEvent(EventNodeAction.Cancelled())
	require.Equal(t, EventNodeAction.String(), name)
	require.Equal(t, EventStatusCancelled, status)
}

func TestCustomControllerLibraryValidation(t *testing.T) {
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
		ctrl, err := NewCustomControllerFromLibrary(tc.path, tc.config)
		require.Error(t, err)
		require.Nil(t, ctrl)
	}
	require.Zero(t, calls)
	ctrl, err := NewCustomControllerFromLibrary("library", "")
	require.Error(t, err)
	require.Nil(t, ctrl)
	require.Equal(t, 1, calls)
}
