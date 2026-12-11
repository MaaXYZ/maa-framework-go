package maa

import (
	"errors"
	"image"
	"testing"
	"time"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/buffer"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

func createTasker(t *testing.T) *Tasker {
	tasker, err := NewTasker()
	require.NoError(t, err)
	require.NotNil(t, tasker)
	return tasker
}

func taskerBind(t *testing.T, tasker *Tasker, ctrl *Controller, res *Resource) {
	err := tasker.BindResource(res)
	require.NoError(t, err)
	err = tasker.BindController(ctrl)
	require.NoError(t, err)
}

// destroyEventually destroys obj, retrying through the native settle window.
// The native AsyncRunner resets its running flag only on the worker's next
// loop after a job's completion is observable, so a destroy issued right
// after a completed job can be rejected as in-use once. Discarding that
// transient error would leak the object and everything still bound to it.
func destroyEventually(t *testing.T, obj interface{ Destroy() error }) {
	t.Helper()
	require.Eventually(t, func() bool { return obj.Destroy() == nil },
		jobConcurrencyTimeout, jobReapInterval/10)
}

func TestNewTasker(t *testing.T) {
	tasker := createTasker(t)
	tasker.Destroy()
}

func TestTasker_PostRecognition_CreateBufferFailure(t *testing.T) {
	tasker := createTasker(t)
	defer tasker.Destroy()

	oldCreate := native.MaaImageBufferCreate
	defer func() { native.MaaImageBufferCreate = oldCreate }()
	native.MaaImageBufferCreate = func() uintptr { return 0 }

	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	taskJob, err := tasker.PostRecognition(RecognitionTypeOCR, OCRParam{Expected: []string{"Hello"}}, img)
	require.Error(t, err)
	require.NotNil(t, taskJob)
	require.True(t, taskJob.Failure())
	require.True(t, taskJob.Done())
	require.ErrorIs(t, taskJob.Error(), err)
}

func TestTasker_PostAction_CreateRectBufferFailure(t *testing.T) {
	tasker := createTasker(t)
	defer tasker.Destroy()

	oldCreate := native.MaaRectCreate
	defer func() { native.MaaRectCreate = oldCreate }()
	native.MaaRectCreate = func() uintptr { return 0 }

	taskJob, err := tasker.PostAction(ActionTypeClick, DoNothingParam{}, Rect{1, 2, 3, 4}, nil)
	require.Error(t, err)
	require.NotNil(t, taskJob)
	require.True(t, taskJob.Failure())
	require.True(t, taskJob.Done())
	require.ErrorIs(t, taskJob.Error(), err)
}

func TestTasker_PostAction_SetRectFailure(t *testing.T) {
	tasker := createTasker(t)
	defer tasker.Destroy()

	oldSet := native.MaaRectSet
	defer func() { native.MaaRectSet = oldSet }()
	native.MaaRectSet = func(handle uintptr, x, y, w, h int32) bool { return false }

	taskJob, err := tasker.PostAction(ActionTypeClick, DoNothingParam{}, Rect{1, 2, 3, 4}, nil)
	require.Error(t, err)
	require.NotNil(t, taskJob)
	require.True(t, taskJob.Failure())
	require.True(t, taskJob.Done())
	require.ErrorIs(t, taskJob.Error(), err)
}

func TestTasker_BindResource(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()

	tasker := createTasker(t)
	defer tasker.Destroy()
	err := tasker.BindResource(res)
	require.NoError(t, err)
}

func TestTasker_BindController(t *testing.T) {
	ctrl := createBlankController(t)
	defer ctrl.Destroy()

	tasker := createTasker(t)
	defer tasker.Destroy()
	err := tasker.BindController(ctrl)
	require.NoError(t, err)
}

func TestTasker_Initialized(t *testing.T) {
	ctrl := createBlankController(t)
	defer ctrl.Destroy()
	connectJob, err := ctrl.PostConnect()
	require.NoError(t, err)
	connected := connectJob.Wait().Success()
	require.True(t, connected)

	res := createResource(t)
	defer res.Destroy()

	tasker := createTasker(t)
	defer tasker.Destroy()
	taskerBind(t, tasker, ctrl, res)

	initialized := tasker.Initialized()
	require.True(t, initialized)
}

func TestTasker_PostPipeline(t *testing.T) {
	ctrl := createBlankController(t)
	defer ctrl.Destroy()
	connectJob, err := ctrl.PostConnect()
	require.NoError(t, err)
	isConnected := connectJob.Wait().Success()
	require.True(t, isConnected)
	screencapJob, err := ctrl.PostScreencap()
	require.NoError(t, err)
	require.True(t, screencapJob.Wait().Success())

	res := createResource(t)
	defer res.Destroy()

	tasker := createTasker(t)
	defer tasker.Destroy()
	taskerBind(t, tasker, ctrl, res)

	pipeline := NewPipeline()
	testTasker_PostPipelineNode := NewNode("TestTasker_PostPipeline").
		SetAction(ActClick(ClickParam{
			Target: NewTargetRect(Rect{100, 200, 100, 100}),
		}))
	pipeline.AddNode(testTasker_PostPipelineNode)

	taskJob, err := tasker.PostTask(testTasker_PostPipelineNode.Name, pipeline)
	require.NoError(t, err)
	got := taskJob.Wait().Success()
	require.True(t, got)
	detail, err := taskJob.GetDetail()
	require.NoError(t, err)
	t.Logf("%#v", detail)
}

func TestTasker_GetTaskDetail_NodesAndGetNodeDetail(t *testing.T) {
	ctrl := createBlankController(t)
	defer ctrl.Destroy()
	connectJob, err := ctrl.PostConnect()
	require.NoError(t, err)
	isConnected := connectJob.Wait().Success()
	require.True(t, isConnected)
	screencapJob, err := ctrl.PostScreencap()
	require.NoError(t, err)
	require.True(t, screencapJob.Wait().Success())

	res := createResource(t)
	defer res.Destroy()

	tasker := createTasker(t)
	defer tasker.Destroy()
	taskerBind(t, tasker, ctrl, res)

	pipeline := NewPipeline()
	testNode := NewNode("TestTasker_GetTaskDetail_NodeIDs").
		SetAction(ActClick(ClickParam{
			Target: NewTargetRect(Rect{100, 200, 100, 100}),
		}))
	pipeline.AddNode(testNode)

	taskJob, err := tasker.PostTask(testNode.Name, pipeline)
	require.NoError(t, err)
	require.True(t, taskJob.Wait().Success())

	detail, err := taskJob.GetDetail()
	require.NoError(t, err)
	require.NotNil(t, detail)
	require.Len(t, detail.Nodes, 1)
	require.NotZero(t, detail.Nodes[0].ID())

	nodeDetail, err := detail.Nodes[0].GetDetail()
	require.NoError(t, err)
	require.NotNil(t, nodeDetail)
	require.Equal(t, detail.Nodes[0].ID(), nodeDetail.ID)
	require.Equal(t, testNode.Name, nodeDetail.Name)
}

func TestTasker_handleOverride(t *testing.T) {
	tasker := &Tasker{}

	type typedNil struct {
		V string
	}

	cases := []struct {
		name     string
		override []any
		want     string
		wantErr  bool
	}{
		{
			name:     "no override",
			override: nil,
			want:     "{}",
		},
		{
			name:     "untyped nil",
			override: []any{nil},
			want:     "{}",
		},
		{
			name:     "typed nil pointer",
			override: []any{(*typedNil)(nil)},
			want:     "{}",
		},
		{
			name:     "nil byte slice",
			override: []any{[]byte(nil)},
			want:     "{}",
		},
		{
			name:     "string passthrough",
			override: []any{`{"A":1}`},
			want:     `{"A":1}`,
		},
		{
			name:     "byte passthrough",
			override: []any{[]byte(`{"A":1}`)},
			want:     `{"A":1}`,
		},
		{
			name:     "marshal object",
			override: []any{map[string]any{"A": 1}},
			want:     `{"A":1}`,
		},
		{
			name: "marshal error is not posted",
			override: []any{map[string]any{
				"f": func() {},
			}},
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			posted := false
			var gotEntry, gotOverride string
			postFunc := func(entry, override string) (*TaskJob, error) {
				posted = true
				gotEntry = entry
				gotOverride = override
				return &TaskJob{}, nil
			}

			taskJob, err := tasker.handleOverride("Entry", postFunc, tc.override...)
			require.NotNil(t, taskJob)
			if tc.wantErr {
				require.Error(t, err)
				require.False(t, posted)
				require.ErrorIs(t, taskJob.Error(), err)
				require.True(t, taskJob.Failure())
				return
			}
			require.NoError(t, err)
			require.True(t, posted)
			require.Equal(t, "Entry", gotEntry)
			require.Equal(t, tc.want, gotOverride)
		})
	}
}

func TestTasker_DetailQueryFailures(t *testing.T) {
	tasker := createTasker(t)
	defer tasker.Destroy()

	_, err := tasker.GetRecognitionDetail(999)
	require.Error(t, err)

	_, err = tasker.GetActionDetail(999)
	require.Error(t, err)

	_, err = tasker.GetWaitFreezesDetail(999)
	require.Error(t, err)
}

func TestTasker_GetNodeDetail_SkipsAbsentSubDetails(t *testing.T) {
	tasker := createTasker(t)
	defer tasker.Destroy()

	oldGetNodeDetail := native.MaaTaskerGetNodeDetail
	defer func() { native.MaaTaskerGetNodeDetail = oldGetNodeDetail }()
	native.MaaTaskerGetNodeDetail = func(_ uintptr, _ int64, _ uintptr, recId, actionId *int64, completed *bool) bool {
		*recId = 0
		*actionId = 0
		*completed = true
		return true
	}

	detail, err := tasker.GetNodeDetail(7)
	require.NoError(t, err)
	require.NotNil(t, detail)
	require.Nil(t, detail.Recognition)
	require.Nil(t, detail.Action)
	require.True(t, detail.RunCompleted)
}

func TestTasker_GetNodeDetailNativeFailureIncludesNodeId(t *testing.T) {
	tasker := createTasker(t)
	defer tasker.Destroy()

	oldGetNodeDetail := native.MaaTaskerGetNodeDetail
	defer func() { native.MaaTaskerGetNodeDetail = oldGetNodeDetail }()
	native.MaaTaskerGetNodeDetail = func(_ uintptr, _ int64, _ uintptr, _ *int64, _ *int64, _ *bool) bool {
		return false
	}

	_, err := tasker.GetNodeDetail(42)
	require.Error(t, err)
	require.ErrorContains(t, err, "nodeId 42")
}

func TestTasker_GetTaskDetailNativeFailureIncludesTaskId(t *testing.T) {
	tasker := createTasker(t)
	defer tasker.Destroy()

	oldGetTaskDetail := native.MaaTaskerGetTaskDetail
	defer func() { native.MaaTaskerGetTaskDetail = oldGetTaskDetail }()
	native.MaaTaskerGetTaskDetail = func(_ uintptr, _ int64, _ uintptr, _ uintptr, _ *uint64, _ *int32) bool {
		return false
	}

	_, err := tasker.GetTaskDetail(7)
	require.Error(t, err)
	require.ErrorContains(t, err, "taskId 7")
}

func TestTasker_GetRecognitionDetailParseFailureIncludesRecId(t *testing.T) {
	tasker := createTasker(t)
	defer tasker.Destroy()

	oldGetRecognitionDetail := native.MaaTaskerGetRecognitionDetail
	defer func() { native.MaaTaskerGetRecognitionDetail = oldGetRecognitionDetail }()
	native.MaaTaskerGetRecognitionDetail = func(_ uintptr, _ int64, _ uintptr, algorithm uintptr, _ *bool, _ uintptr, detailJson uintptr, _ uintptr, _ uintptr) bool {
		// "OCR" takes the non-combined parse path; the invalid JSON fails parsing.
		buffer.NewStringBufferByHandle(algorithm).Set("OCR")
		buffer.NewStringBufferByHandle(detailJson).Set("{invalid")
		return true
	}

	_, err := tasker.GetRecognitionDetail(5)
	require.Error(t, err)
	require.ErrorContains(t, err, "recId 5")
}

func TestTasker_GetActionDetailParseFailureIncludesActionId(t *testing.T) {
	tasker := createTasker(t)
	defer tasker.Destroy()

	oldGetActionDetail := native.MaaTaskerGetActionDetail
	defer func() { native.MaaTaskerGetActionDetail = oldGetActionDetail }()
	native.MaaTaskerGetActionDetail = func(_ uintptr, _ int64, _ uintptr, action uintptr, _ uintptr, _ *bool, detailJson uintptr) bool {
		buffer.NewStringBufferByHandle(action).Set("Click")
		buffer.NewStringBufferByHandle(detailJson).Set("{invalid")
		return true
	}

	_, err := tasker.GetActionDetail(9)
	require.Error(t, err)
	require.ErrorContains(t, err, "actionId 9")
}

func TestTasker_GetNodeDetailNestedFailureIncludesBothIds(t *testing.T) {
	tasker := createTasker(t)
	defer tasker.Destroy()

	oldGetNodeDetail := native.MaaTaskerGetNodeDetail
	oldGetRecognitionDetail := native.MaaTaskerGetRecognitionDetail
	defer func() {
		native.MaaTaskerGetNodeDetail = oldGetNodeDetail
		native.MaaTaskerGetRecognitionDetail = oldGetRecognitionDetail
	}()
	native.MaaTaskerGetNodeDetail = func(_ uintptr, _ int64, _ uintptr, recId, actionId *int64, completed *bool) bool {
		*recId = 77
		*actionId = 0
		*completed = true
		return true
	}
	native.MaaTaskerGetRecognitionDetail = func(_ uintptr, _ int64, _ uintptr, _ uintptr, _ *bool, _ uintptr, _ uintptr, _ uintptr, _ uintptr) bool {
		return false
	}

	_, err := tasker.GetNodeDetail(42)
	require.Error(t, err)
	require.ErrorContains(t, err, "nodeId 42")
	require.ErrorContains(t, err, "recId 77")
}

func TestTasker_Running(t *testing.T) {
	ctrl := createBlankController(t)
	defer ctrl.Destroy()
	connectJob, err := ctrl.PostConnect()
	require.NoError(t, err)
	isConnected := connectJob.Wait().Success()
	require.True(t, isConnected)

	res := createResource(t)
	defer res.Destroy()

	tasker := createTasker(t)
	defer tasker.Destroy()
	taskerBind(t, tasker, ctrl, res)

	got := tasker.Running()
	require.False(t, got)
}

func TestTasker_PostStop(t *testing.T) {
	ctrl := createBlankController(t)
	defer func() {
		require.Eventually(t, func() bool { return ctrl.Destroy() == nil }, 5*time.Second, 10*time.Millisecond)
	}()
	connectJob, err := ctrl.PostConnect()
	require.NoError(t, err)
	isConnected := connectJob.Wait().Success()
	require.True(t, isConnected)

	res := createResource(t)
	defer res.Destroy()

	tasker := createTasker(t)
	defer tasker.Destroy()
	taskerBind(t, tasker, ctrl, res)

	stopJob, err := tasker.PostStop()
	require.NoError(t, err)
	ok := stopJob.Wait().Success()
	require.True(t, ok)
}

func TestTasker_StoppedTaskReportsCancelled(t *testing.T) {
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

func TestTasker_GetResource(t *testing.T) {
	res1 := createResource(t)
	defer res1.Destroy()

	tasker := createTasker(t)
	defer tasker.Destroy()
	err := tasker.BindResource(res1)
	require.NoError(t, err)

	res2 := tasker.GetResource()
	require.NotNil(t, res2)
	require.Equal(t, res1.handle, res2.handle)
}

func TestTasker_GetController(t *testing.T) {
	ctrl1 := createBlankController(t)
	defer ctrl1.Destroy()

	tasker := createTasker(t)
	defer tasker.Destroy()
	err := tasker.BindController(ctrl1)
	require.NoError(t, err)

	ctrl2 := tasker.GetController()
	require.NotNil(t, ctrl2)
	require.Equal(t, ctrl1.handle, ctrl2.handle)
}

func TestTasker_ClearCache(t *testing.T) {
	ctrl := createBlankController(t)
	defer ctrl.Destroy()
	connectJob, err := ctrl.PostConnect()
	require.NoError(t, err)
	isConnected := connectJob.Wait().Success()
	require.True(t, isConnected)

	res := createResource(t)
	defer res.Destroy()

	tasker := createTasker(t)
	defer tasker.Destroy()
	taskerBind(t, tasker, ctrl, res)

	err = tasker.ClearCache()
	require.NoError(t, err)
}

func TestTasker_GetLatestNode(t *testing.T) {
	ctrl := createBlankController(t)
	defer func() { require.NoError(t, ctrl.Destroy()) }()
	connectJob, err := ctrl.PostConnect()
	require.NoError(t, err)
	require.True(t, connectJob.Wait().Success())

	res := createResource(t)
	defer func() { require.NoError(t, res.Destroy()) }()

	tasker := createTasker(t)
	defer func() {
		// A native job's status can become terminal before its worker finishes
		// releasing callbacks. Retry the owner before releasing its bindings.
		require.Eventually(t, func() bool { return tasker.Destroy() == nil }, 5*time.Second, 10*time.Millisecond)
	}()
	taskerBind(t, tasker, ctrl, res)

	const name = "LatestNode"
	pipeline := NewPipeline().AddNode(NewNode(name).
		SetRecognition(RecDirectHit()).
		SetAction(ActDoNothing()))
	job, err := tasker.PostTask(name, pipeline)
	require.NoError(t, err)
	require.True(t, job.Wait().Success())

	detail, err := tasker.GetLatestNode(name)
	require.NoError(t, err)
	require.Equal(t, name, detail.Name)
	require.True(t, detail.RunCompleted)
	taskDetail, err := job.GetDetail()
	require.NoError(t, err)
	require.Len(t, taskDetail.Nodes, 1)
	require.Equal(t, taskDetail.Nodes[0].ID(), detail.ID)
}

func TestTasker_OverridePipeline(t *testing.T) {
	ctrl := createBlankController(t)
	defer ctrl.Destroy()
	connectJob, err := ctrl.PostConnect()
	require.NoError(t, err)
	isConnected := connectJob.Wait().Success()
	require.True(t, isConnected)
	screencapJob, err := ctrl.PostScreencap()
	require.NoError(t, err)
	require.True(t, screencapJob.Wait().Success())

	res := createResource(t)
	defer res.Destroy()

	tasker := createTasker(t)
	defer tasker.Destroy()
	taskerBind(t, tasker, ctrl, res)

	pipeline := NewPipeline()
	testNode := NewNode("TestTasker_OverridePipeline").
		SetAction(ActClick(ClickParam{
			Target: NewTargetRect(Rect{100, 200, 100, 100}),
		}))
	pipeline.AddNode(testNode)

	// Start a task
	taskJob, err := tasker.PostTask(testNode.Name, pipeline)
	require.NoError(t, err)

	// Override the pipeline while task is running
	overridePipeline := NewPipeline()
	overrideNode := NewNode("TestTasker_OverridePipeline").
		SetAction(ActClick(ClickParam{
			Target: NewTargetRect(Rect{200, 300, 100, 100}),
		}))
	overridePipeline.AddNode(overrideNode)

	// Test OverridePipeline with a Pipeline object
	got := taskJob.OverridePipeline(overridePipeline)
	// Note: OverridePipeline may return false if the task has already completed
	// The important thing is that it doesn't panic and executes correctly
	t.Logf("OverridePipeline result: %v", got)

	// Wait for task to complete
	success := taskJob.Wait().Success()
	require.True(t, success)
}
