package maa

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseEvent(t *testing.T) {
	testCases := []struct {
		name   string
		msg    string
		expect string
		status EventStatus
	}{
		{
			name:   "SucceededSuffix",
			msg:    "Node.PipelineNode.Succeeded",
			expect: "Node.PipelineNode",
			status: EventStatusSucceeded,
		},
		{
			name:   "FailedSuffix",
			msg:    "Node.NextList.Failed",
			expect: "Node.NextList",
			status: EventStatusFailed,
		},
		{
			name:   "StartingSuffix",
			msg:    "Node.WaitFreezes.Starting",
			expect: "Node.WaitFreezes",
			status: EventStatusStarting,
		},
		{
			name:   "CancelledSuffix",
			msg:    "Node.Action.Cancelled",
			expect: "Node.Action",
			status: EventStatusCancelled,
		},
		{
			name:   "FamilyNameWithoutStatusSuffix",
			msg:    "Resource.Loading",
			expect: "Resource.Loading",
			status: EventStatusUnknown,
		},
		{
			name:   "UnknownStatusSuffix",
			msg:    "Tasker.Task.Completed",
			expect: "Tasker.Task.Completed",
			status: EventStatusUnknown,
		},
		{
			name:   "NoDot",
			msg:    "Starting",
			expect: "Starting",
			status: EventStatusUnknown,
		},
		{
			name:   "EmptyMessage",
			msg:    "",
			expect: "",
			status: EventStatusUnknown,
		},
		{
			name:   "BareStatusSuffix",
			msg:    ".Failed",
			expect: "",
			status: EventStatusFailed,
		},
		{
			name:   "NameEndingInStatusWord",
			msg:    "Custom.Starting",
			expect: "Custom",
			status: EventStatusStarting,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			name, status := parseEvent(tc.msg)
			require.Equal(t, tc.expect, name)
			require.Equal(t, tc.status, status)
		})
	}
}

// Upstream attaches reco_ids and elapsed only to the WaitFreezes completion
// events; the Starting payload carries neither key.
func TestEvent_NodeWaitFreezesStartingPayloadShape(t *testing.T) {
	var got NodeWaitFreezesDetail
	calls := 0
	sink := &contextEventSinkAdapter{onNodeWaitFreezes: func(_ *Context, status EventStatus, detail NodeWaitFreezesDetail) {
		calls++
		require.Equal(t, EventStatusStarting, status)
		got = detail
	}}
	callback := &eventCallback{sink: sink}
	callback.handleRaw(0, EventNodeWaitFreezes.Starting(), []byte(
		`{"task_id":17,"wf_id":23,"name":"Click","phase":"pre","roi":[1,2,3,4],"param":{"time":120,"threshold":0.95},"focus":null}`))

	require.Equal(t, 1, calls)
	require.Equal(t, int64(17), got.TaskID)
	require.Nil(t, got.RecoIDs)
	require.Zero(t, got.Elapsed)
}

// The external-handle fallback used for Tasker family events requires a
// non-zero handle; zero handles are rejected as closed before the sink runs.
func TestEvent_TaskerTaskDetailDecode(t *testing.T) {
	var got TaskerTaskDetail
	calls := 0
	sink := &taskerEventSinkAdapter{onTaskerTask: func(status EventStatus, detail TaskerTaskDetail) {
		calls++
		require.Equal(t, EventStatusSucceeded, status)
		got = detail
	}}
	callback := &eventCallback{sink: sink}
	callback.handleRaw(98765, EventTaskerTask.Succeeded(), []byte(
		`{"task_id":101,"entry":"Entry","uuid":"6b3d2f01-9c44-4e2f-8e97-1b2b3c4d5e6f","hash":"0123abcd"}`))

	require.Equal(t, 1, calls)
	require.Equal(t, int64(101), got.TaskID)
	require.Equal(t, "Entry", got.Entry)
	require.Equal(t, "6b3d2f01-9c44-4e2f-8e97-1b2b3c4d5e6f", got.UUID)
	require.Equal(t, "0123abcd", got.Hash)
}

func TestEvent_NodeNextListDetailDecode(t *testing.T) {
	var got NodeNextListDetail
	calls := 0
	sink := &contextEventSinkAdapter{onNodeNextList: func(_ *Context, status EventStatus, detail NodeNextListDetail) {
		calls++
		require.Equal(t, EventStatusStarting, status)
		got = detail
	}}
	callback := &eventCallback{sink: sink}
	callback.handleRaw(0, EventNodeNextList.Starting(), []byte(
		`{"task_id":5,"name":"A","list":[{"name":"B"},{"name":"C","jump_back":true,"anchor":true}],"focus":null}`))

	require.Equal(t, 1, calls)
	require.Equal(t, int64(5), got.TaskID)
	require.Equal(t, "A", got.Name)
	require.Equal(t, []NextItem{
		{Name: "B"},
		{Name: "C", JumpBack: true, Anchor: true},
	}, got.List)
}

// Pins the per-family identifier fields: node_id for the Node.*Node details,
// reco_id for Node.Recognition, and action_id for Node.Action.
func TestEvent_NodeDetailIDDecode(t *testing.T) {
	t.Run("PipelineNodeNodeID", func(t *testing.T) {
		var got NodePipelineNodeDetail
		sink := &contextEventSinkAdapter{onNodePipelineNode: func(_ *Context, status EventStatus, detail NodePipelineNodeDetail) {
			require.Equal(t, EventStatusStarting, status)
			got = detail
		}}
		(&eventCallback{sink: sink}).handleRaw(0, EventNodePipelineNode.Starting(), []byte(
			`{"task_id":7,"node_id":100000001,"name":"A","focus":null}`))
		require.Equal(t, int64(7), got.TaskID)
		require.Equal(t, int64(100000001), got.NodeID)
		require.Equal(t, "A", got.Name)
	})
	t.Run("RecognitionNodeNodeID", func(t *testing.T) {
		var got NodeRecognitionNodeDetail
		sink := &contextEventSinkAdapter{onNodeRecognitionNode: func(_ *Context, status EventStatus, detail NodeRecognitionNodeDetail) {
			require.Equal(t, EventStatusFailed, status)
			got = detail
		}}
		(&eventCallback{sink: sink}).handleRaw(0, EventNodeRecognitionNode.Failed(), []byte(
			`{"task_id":7,"node_id":100000002,"name":"R","focus":null}`))
		require.Equal(t, int64(100000002), got.NodeID)
		require.Equal(t, "R", got.Name)
	})
	t.Run("ActionNodeNodeID", func(t *testing.T) {
		var got NodeActionNodeDetail
		sink := &contextEventSinkAdapter{onNodeActionNode: func(_ *Context, status EventStatus, detail NodeActionNodeDetail) {
			require.Equal(t, EventStatusSucceeded, status)
			got = detail
		}}
		(&eventCallback{sink: sink}).handleRaw(0, EventNodeActionNode.Succeeded(), []byte(
			`{"task_id":7,"node_id":100000003,"name":"Act","focus":null}`))
		require.Equal(t, int64(100000003), got.NodeID)
		require.Equal(t, "Act", got.Name)
	})
	t.Run("RecognitionRecoID", func(t *testing.T) {
		var got NodeRecognitionDetail
		sink := &contextEventSinkAdapter{onNodeRecognition: func(_ *Context, status EventStatus, detail NodeRecognitionDetail) {
			require.Equal(t, EventStatusStarting, status)
			got = detail
		}}
		(&eventCallback{sink: sink}).handleRaw(0, EventNodeRecognition.Starting(), []byte(
			`{"task_id":7,"reco_id":300000001,"name":"Rec","focus":null}`))
		require.Equal(t, int64(300000001), got.RecognitionID)
		require.Equal(t, "Rec", got.Name)
	})
	t.Run("ActionActionID", func(t *testing.T) {
		var got NodeActionDetail
		sink := &contextEventSinkAdapter{onNodeAction: func(_ *Context, status EventStatus, detail NodeActionDetail) {
			require.Equal(t, EventStatusFailed, status)
			got = detail
		}}
		(&eventCallback{sink: sink}).handleRaw(0, EventNodeAction.Failed(), []byte(
			`{"task_id":7,"action_id":400000001,"name":"Do","focus":null}`))
		require.Equal(t, int64(400000001), got.ActionID)
		require.Equal(t, "Do", got.Name)
	})
}

// Upstream payloads carry keys the Go detail types do not decode: Resource.Loading
// adds "type", Node.Recognition may add "anchor" and terminal "reco_details", and
// the Node.*Node terminal events add node_details/reco_details/action_details.
// Dispatch must tolerate all of them with the default decoder.
func TestEvent_DetailUnknownKeysTolerated(t *testing.T) {
	t.Run("ResourceLoadingTypeKey", func(t *testing.T) {
		var got ResourceLoadingDetail
		calls := 0
		sink := &resourceEventSinkAdapter{onResourceLoading: func(status EventStatus, detail ResourceLoadingDetail) {
			calls++
			require.Equal(t, EventStatusStarting, status)
			got = detail
		}}
		(&eventCallback{sink: sink}).handleRaw(98766, EventResourceLoading.Starting(), []byte(
			`{"res_id":9,"path":"/res","type":"Bundle","hash":"abc"}`))
		require.Equal(t, 1, calls)
		require.Equal(t, int64(9), got.ResID)
		require.Equal(t, "/res", got.Path)
		require.Equal(t, "abc", got.Hash)
	})
	t.Run("RecognitionAnchorAndRecoDetails", func(t *testing.T) {
		var got NodeRecognitionDetail
		calls := 0
		sink := &contextEventSinkAdapter{onNodeRecognition: func(_ *Context, status EventStatus, detail NodeRecognitionDetail) {
			calls++
			require.Equal(t, EventStatusSucceeded, status)
			got = detail
		}}
		(&eventCallback{sink: sink}).handleRaw(0, EventNodeRecognition.Succeeded(), []byte(
			`{"task_id":7,"reco_id":300000002,"name":"R","focus":null,"anchor":"A0","reco_details":{"box":[1,2,3,4]}}`))
		require.Equal(t, 1, calls)
		require.Equal(t, int64(300000002), got.RecognitionID)
		require.Equal(t, "R", got.Name)
	})
	t.Run("PipelineNodeTerminalDetailKeys", func(t *testing.T) {
		var got NodePipelineNodeDetail
		calls := 0
		sink := &contextEventSinkAdapter{onNodePipelineNode: func(_ *Context, status EventStatus, detail NodePipelineNodeDetail) {
			calls++
			require.Equal(t, EventStatusSucceeded, status)
			got = detail
		}}
		(&eventCallback{sink: sink}).handleRaw(0, EventNodePipelineNode.Succeeded(), []byte(
			`{"task_id":7,"node_id":100000004,"name":"N","focus":null,"node_details":{"focus":true},"reco_details":null,"action_details":null}`))
		require.Equal(t, 1, calls)
		require.Equal(t, int64(100000004), got.NodeID)
		require.Equal(t, "N", got.Name)
	})
}

// Pins the documented drop behavior on families beyond WaitFreezes: events
// with an unknown family name are ignored, and undecodable details are
// dropped without invoking the sink.
func TestEvent_UnknownFamilyAndUndecodableDetailDropped(t *testing.T) {
	t.Run("UnknownFamilyName", func(t *testing.T) {
		calls := 0
		sink := &taskerEventSinkAdapter{onTaskerTask: func(EventStatus, TaskerTaskDetail) {
			calls++
		}}
		(&eventCallback{sink: sink}).handleRaw(98765, "Node.Assistant.Starting", []byte(`{"task_id":1}`))
		require.Equal(t, 0, calls, "unknown family name must not reach the sink")
	})
	t.Run("UndecodableDetail", func(t *testing.T) {
		calls := 0
		sink := &taskerEventSinkAdapter{onTaskerTask: func(EventStatus, TaskerTaskDetail) {
			calls++
		}}
		(&eventCallback{sink: sink}).handleRaw(98765, EventTaskerTask.Succeeded(), []byte(`{"task_id":"not-a-number"}`))
		require.Equal(t, 0, calls, "undecodable detail must not reach the sink")
	})
}

func TestEvent_FocusDecoding(t *testing.T) {
	testCases := []struct {
		name   string
		focus  string
		expect any
	}{
		{name: "NullFocus", focus: `"focus":null,`, expect: nil},
		{name: "ObjectFocus", focus: `"focus":{"k":1},`, expect: map[string]any{"k": float64(1)}},
		{name: "MissingFocus", focus: "", expect: nil},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var got any
			calls := 0
			sink := &contextEventSinkAdapter{onNodePipelineNode: func(_ *Context, status EventStatus, detail NodePipelineNodeDetail) {
				calls++
				require.Equal(t, EventStatusSucceeded, status)
				got = detail.Focus
			}}
			payload := `{"task_id":1,"node_id":2,` + tc.focus + `"name":"N"}`
			(&eventCallback{sink: sink}).handleRaw(0, EventNodePipelineNode.Succeeded(), []byte(payload))
			require.Equal(t, 1, calls)
			require.Equal(t, tc.expect, got)
		})
	}
}

func TestEvent_RuntimeObservationCorrelation(t *testing.T) {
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
	status, err := tasker.GetRecognitionImageStatus(reco.RecognitionID)
	require.NoError(t, err)
	require.NotEmpty(t, status)
	require.NoError(t, tasker.ClearCache())
	_, err = tasker.GetRecognitionImageStatus(reco.RecognitionID)
	require.Error(t, err)
}

func TestEvent_String(t *testing.T) {
	for event, want := range map[Event]string{
		EventResourceLoading:     "Resource.Loading",
		EventControllerAction:    "Controller.Action",
		EventTaskerTask:          "Tasker.Task",
		EventContextTask:         "Context.Task",
		EventNodePipelineNode:    "Node.PipelineNode",
		EventNodeRecognitionNode: "Node.RecognitionNode",
		EventNodeActionNode:      "Node.ActionNode",
		EventNodeNextList:        "Node.NextList",
		EventNodeRecognition:     "Node.Recognition",
		EventNodeAction:          "Node.Action",
		EventNodeTransition:      "Node.Transition",
		EventNodeWaitFreezes:     "Node.WaitFreezes",
	} {
		t.Run(want, func(t *testing.T) {
			require.Equal(t, want, event.String())
		})
	}
}

func TestEvent_StatusSuffixes(t *testing.T) {
	cases := []struct {
		event     Event
		starting  string
		succeeded string
		failed    string
		cancelled string
	}{
		{EventResourceLoading, "Resource.Loading.Starting", "Resource.Loading.Succeeded", "Resource.Loading.Failed", ""},
		{EventNodeAction, "Node.Action.Starting", "Node.Action.Succeeded", "Node.Action.Failed", "Node.Action.Cancelled"},
		{EventNodeWaitFreezes, "Node.WaitFreezes.Starting", "Node.WaitFreezes.Succeeded", "Node.WaitFreezes.Failed", ""},
		{EventTaskerTask, "", "", "", "Tasker.Task.Cancelled"},
		{EventContextTask, "", "", "", "Context.Task.Cancelled"},
	}
	for _, tc := range cases {
		t.Run(tc.event.String(), func(t *testing.T) {
			if tc.starting != "" {
				require.Equal(t, tc.starting, tc.event.Starting())
			}
			if tc.succeeded != "" {
				require.Equal(t, tc.succeeded, tc.event.Succeeded())
			}
			if tc.failed != "" {
				require.Equal(t, tc.failed, tc.event.Failed())
			}
			if tc.cancelled != "" {
				require.Equal(t, tc.cancelled, tc.event.Cancelled())
			}
		})
	}
}

func TestEvent_NodeWaitFreezesDispatch(t *testing.T) {
	for _, status := range []EventStatus{EventStatusStarting, EventStatusSucceeded, EventStatusFailed} {
		name := map[EventStatus]string{EventStatusStarting: "Starting", EventStatusSucceeded: "Succeeded", EventStatusFailed: "Failed"}[status]
		t.Run(name, func(t *testing.T) {
			var captured *Context
			calls := 0
			sink := &contextEventSinkAdapter{onNodeWaitFreezes: func(ctx *Context, got EventStatus, detail NodeWaitFreezesDetail) {
				calls++
				captured = ctx
				require.Equal(t, status, got)
				require.Equal(t, int64(17), detail.TaskID)
				require.Equal(t, int64(23), detail.WfID)
				require.Equal(t, "Click", detail.Name)
				require.Equal(t, "pre", detail.Phase)
				require.Equal(t, Rect{1, 2, 3, 4}, detail.ROI)
				require.Equal(t, float64(120), detail.Param["time"])
				require.Equal(t, []int64{31, 32}, detail.RecoIDs)
				require.Equal(t, uint64(150), detail.Elapsed)
				done, err := ctx.state.begin()
				require.NoError(t, err)
				done()
			}}
			callback := &eventCallback{sink: sink}
			callback.handleRaw(0, "Node.WaitFreezes."+name, []byte(`{"task_id":17,"wf_id":23,"name":"Click","phase":"pre","roi":[1,2,3,4],"param":{"time":120,"threshold":0.95},"reco_ids":[31,32],"elapsed":150,"focus":{"test":true}}`))
			require.Equal(t, 1, calls)
			require.NotNil(t, captured)
			_, err := captured.state.begin()
			require.ErrorIs(t, err, ErrClosed)
		})
	}
}

func TestEvent_NodeWaitFreezesInvalidPayloadAndOptionalSink(t *testing.T) {
	sink := &contextEventSinkAdapter{onNodeWaitFreezes: func(*Context, EventStatus, NodeWaitFreezesDetail) {
		t.Fatal("invalid payload reached the listener")
	}}
	callback := &eventCallback{sink: sink}
	callback.handleRaw(0, EventNodeWaitFreezes.Starting(), []byte(`{"roi":"invalid"}`))
	callback.handleRaw(0, EventNodeWaitFreezes.Starting(), []byte(`{`))
	// Listeners that do not implement the optional extension remain valid.
	callback.sink = struct{}{}
	callback.handleRaw(0, EventNodeWaitFreezes.Starting(), []byte(`{}`))
}

func TestTasker_OnNodeWaitFreezesInContext(t *testing.T) {
	tasker := createTasker(t)
	id := tasker.OnNodeWaitFreezesInContext(func(*Context, EventStatus, NodeWaitFreezesDetail) {})
	require.NotZero(t, id)
	tasker.RemoveContextSink(id)
	require.NoError(t, tasker.Destroy())
	require.Zero(t, tasker.OnNodeWaitFreezesInContext(nil))
}
