package maa

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newContextTestContext(t *testing.T) (*Controller, *Resource, *Tasker) {
	t.Helper()
	ctrl := createBlankController(t)
	connectJob, err := ctrl.PostConnect()
	require.NoError(t, err)
	require.True(t, connectJob.Wait().Success())

	res := createResource(t)
	tasker := createTasker(t)
	taskerBind(t, tasker, ctrl, res)
	t.Cleanup(func() {
		destroyEventually(t, tasker)
		destroyEventually(t, res)
		destroyEventually(t, ctrl)
	})
	return ctrl, res, tasker
}

func TestContext_RunAndOverride(t *testing.T) {
	buildLaunchPipeline := func(nodeName, actionName string) *Pipeline {
		pipeline := NewPipeline()
		pipeline.AddNode(NewNode(nodeName).SetAction(ActCustom(CustomActionParam{CustomAction: actionName})))
		return pipeline
	}

	cases := []struct {
		name       string
		entry      string
		actionName string
		makeAction func(t *testing.T, res *Resource) CustomActionRunner
		build      func() *Pipeline
	}{
		{
			name:       "RunTask",
			entry:      "TestContext_RunPipeline",
			actionName: "TestContext_RunPipelineAct",
			makeAction: func(t *testing.T, _ *Resource) CustomActionRunner { return &testContextRunTaskAct{t} },
			build: func() *Pipeline {
				return buildLaunchPipeline("TestContext_RunPipeline", "TestContext_RunPipelineAct")
			},
		},
		{
			name:       "RunRecognition",
			entry:      "TestContext_RunRecognition",
			actionName: "TestContext_RunRecognitionAct",
			makeAction: func(t *testing.T, _ *Resource) CustomActionRunner { return &testContextRunRecognitionAct{t} },
			build: func() *Pipeline {
				pipeline := NewPipeline()
				pipeline.AddNode(NewNode("TestContext_RunRecognition").AddNext("RunRecognition").AddNext("Stop"))
				pipeline.AddNode(NewNode("RunRecognition").SetRecognition(RecCustom(CustomRecognitionParam{CustomRecognition: "TestContext_RunRecognitionAct"})))
				pipeline.AddNode(NewNode("Stop"))
				return pipeline
			},
		},
		{
			name:       "RunAction",
			entry:      "TestContext_RunAction",
			actionName: "TestContext_RunActionAct",
			makeAction: func(t *testing.T, _ *Resource) CustomActionRunner { return &testContextRunActionAct{t} },
			build: func() *Pipeline {
				return buildLaunchPipeline("TestContext_RunAction", "TestContext_RunActionAct")
			},
		},
		{
			name:       "OverridePipeline",
			entry:      "TestContext_OverridePipeline",
			actionName: "TestContext_OverridePipelineAct",
			makeAction: func(t *testing.T, _ *Resource) CustomActionRunner { return &testContextOverriderPipelineAct{t} },
			build: func() *Pipeline {
				return buildLaunchPipeline("TestContext_OverridePipeline", "TestContext_OverridePipelineAct")
			},
		},
		{
			name:       "OverrideNext",
			entry:      "TestContext_OverrideNext",
			actionName: "TestContext_OverrideNextAct",
			makeAction: func(t *testing.T, _ *Resource) CustomActionRunner { return &testContextOverrideNextAct{t} },
			build: func() *Pipeline {
				return buildLaunchPipeline("TestContext_OverrideNext", "TestContext_OverrideNextAct")
			},
		},
		{
			name:       "OverridePipelineEdges",
			entry:      "TestContext_OverridePipelineEdge",
			actionName: "TestContext_OverridePipelineEdgeAct",
			makeAction: func(t *testing.T, _ *Resource) CustomActionRunner { return &testContextOverridePipelineEdgeAct{t} },
			build: func() *Pipeline {
				return buildLaunchPipeline("TestContext_OverridePipelineEdge", "TestContext_OverridePipelineEdgeAct")
			},
		},
		{
			name:       "OverrideNextEdges",
			entry:      "TestContext_OverrideNextEdge",
			actionName: "TestContext_OverrideNextEdgeAct",
			makeAction: func(t *testing.T, res *Resource) CustomActionRunner {
				runs := &[]string{}
				require.NoError(t, res.RegisterCustomAction("TestContext_OverrideNextEdgeTaskAct", &testContextOverrideNextEdgeTaskAct{runs}))
				return &testContextOverrideNextEdgeAct{t, runs}
			},
			build: func() *Pipeline {
				return buildLaunchPipeline("TestContext_OverrideNextEdge", "TestContext_OverrideNextEdgeAct")
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, res, tasker := newContextTestContext(t)
			action := tc.makeAction(t, res)
			require.NoError(t, res.RegisterCustomAction(tc.actionName, action))
			pipeline := tc.build()
			job, err := tasker.PostTask(tc.entry, pipeline)
			require.NoError(t, err)
			require.True(t, job.Wait().Success())
		})
	}
}

type testContextRunTaskAct struct {
	t *testing.T
}

func (t *testContextRunTaskAct) Run(ctx *Context, _ *CustomActionArg) bool {
	pipeline := NewPipeline()
	testNode := NewNode("Test").
		SetAction(ActClick(ClickParam{
			Target: NewTargetRect(Rect{100, 100, 10, 10}),
		}))
	pipeline.AddNode(testNode)

	detail, err := ctx.RunTask(testNode.Name, pipeline)
	require.NoError(t.t, err)
	require.NotNil(t.t, detail)
	return true
}

type testContextRunRecognitionAct struct {
	t *testing.T
}

func (t *testContextRunRecognitionAct) Run(ctx *Context, _ *CustomActionArg) bool {
	img, err := ctx.GetTasker().GetController().CacheImage()
	require.NoError(t.t, err)
	require.NotNil(t.t, img)

	pipeline := NewPipeline()
	testNode := NewNode("Test").
		SetRecognition(RecOCR(OCRParam{
			Expected: []string{"Hello"},
		}))
	pipeline.AddNode(testNode)

	detail, err := ctx.RunRecognition("Test", img, pipeline)
	require.NoError(t.t, err)
	require.NotNil(t.t, detail)
	return true
}

type testContextRunActionAct struct {
	t *testing.T
}

func (a testContextRunActionAct) Run(ctx *Context, arg *CustomActionArg) bool {
	pipeline := NewPipeline()
	testNode := NewNode("Test").
		SetAction(ActClick(ClickParam{
			Target: NewTargetRect(Rect{100, 100, 10, 10}),
		}))
	pipeline.AddNode(testNode)

	detail, err := ctx.RunAction(testNode.Name, arg.Box, arg.RecognitionDetail.DetailJson, pipeline)
	require.NoError(a.t, err)
	require.NotNil(a.t, detail)
	return true
}

type testContextOverriderPipelineAct struct {
	t *testing.T
}

func (t *testContextOverriderPipelineAct) Run(ctx *Context, _ *CustomActionArg) bool {
	pipeline1 := NewPipeline()
	testNode1 := NewNode("Test").
		SetAction(ActClick(ClickParam{
			Target: NewTargetRect(Rect{100, 100, 10, 10}),
		}))
	pipeline1.AddNode(testNode1)

	detail1, err := ctx.RunTask(testNode1.Name, pipeline1)
	require.NoError(t.t, err)
	require.NotNil(t.t, detail1)

	pipeline2 := NewPipeline()
	testNode2 := NewNode("Test").
		SetAction(ActClick(ClickParam{
			Target: NewTargetRect(Rect{200, 200, 10, 10}),
		}))
	pipeline2.AddNode(testNode2)

	err = ctx.OverridePipeline(pipeline2)
	require.NoError(t.t, err)

	detail2, err2 := ctx.RunTask("Test")
	require.NoError(t.t, err2)
	require.NotNil(t.t, detail2)
	return true
}

type testContextOverrideNextAct struct {
	t *testing.T
}

func (t *testContextOverrideNextAct) Run(ctx *Context, _ *CustomActionArg) bool {
	pipeline := NewPipeline()
	testNode := NewNode("Test").
		SetNext([]NextItem{
			{Name: "TaskA"},
		})
	pipeline.AddNode(testNode)
	taskANode := NewNode("TaskA")
	pipeline.AddNode(taskANode)
	taskBNode := NewNode("TaskB")
	pipeline.AddNode(taskBNode)

	err := ctx.OverridePipeline(pipeline)
	require.NoError(t.t, err)

	err = ctx.OverrideNext(testNode.Name, []NextItem{{Name: "TaskB"}})
	require.NoError(t.t, err)

	detail, err2 := ctx.RunTask(testNode.Name, pipeline)
	require.NoError(t.t, err2)
	require.NotNil(t.t, detail)
	return true
}

func TestContext_handleOverride(t *testing.T) {
	ctx := &Context{}

	got, err := ctx.handleOverride(`{"A":1}`, `{"B":2}`)
	require.NoError(t, err)
	require.Equal(t, `{"A":1}`, got)

	got, err = ctx.handleOverride(map[string]any{"f": func() {}})
	require.Error(t, err)
	require.Empty(t, got)
}

type testContextGetNodeDataAct struct {
	t *testing.T
}

func (a *testContextGetNodeDataAct) Run(ctx *Context, _ *CustomActionArg) bool {
	for _, tc := range []struct {
		name string
		run  func(*Context)
	}{
		{"DirectHit", a.testDirectHitRecognition},
		{"Click", a.testClickAction},
		{"NodeAttributes", a.testNodeAttributes},
	} {
		a.t.Run(tc.name, func(t *testing.T) {
			tc.run(ctx)
		})
	}
	return true
}

func (a *testContextGetNodeDataAct) testDirectHitRecognition(ctx *Context) {
	raw := map[string]any{
		"test_direct_hit": map[string]any{
			"recognition": map[string]any{
				"type": "DirectHit",
			},
		},
	}
	ctx.OverridePipeline(raw)

	nodeData, err := ctx.GetNode("test_direct_hit")
	assert.NoError(a.t, err)
	assert.NotNil(a.t, nodeData)
	assert.Equal(a.t, RecognitionTypeDirectHit, nodeData.Recognition.Type)
}

func (a *testContextGetNodeDataAct) testClickAction(ctx *Context) {
	raw := map[string]any{
		"test_click": map[string]any{
			"action": map[string]any{
				"type": "Click",
				"param": map[string]any{
					"target":        []int{100, 200, 50, 50},
					"target_offset": []int{10, 10, 0, 0},
					"contact":       1,
				},
			},
		},
	}
	ctx.OverridePipeline(raw)

	nodeData, err := ctx.GetNode("test_click")
	assert.NoError(a.t, err)
	assert.NotNil(a.t, nodeData)
	assert.Equal(a.t, ActionTypeClick, nodeData.Action.Type)
	assert.IsType(a.t, (*ClickParam)(nil), nodeData.Action.Param)

	clickParam := nodeData.Action.Param.(*ClickParam)
	assert.Equal(a.t, 1, clickParam.Contact)
}

func (a *testContextGetNodeDataAct) testNodeAttributes(ctx *Context) {
	raw := map[string]any{
		"test_attributes": map[string]any{
			"recognition": map[string]any{
				"type": "DirectHit",
			},
			"action": map[string]any{
				"type": "Click",
			},
			"next": []any{
				"NodeA",
				map[string]any{
					"name":      "NodeB",
					"jump_back": true,
				},
				map[string]any{
					"name":   "AnchorX",
					"anchor": true,
				},
			},
			"rate_limit": 500,
			"timeout":    30000,
			"on_error": []any{
				"ErrorHandler",
			},
			"inverse":    true,
			"enabled":    true,
			"max_hit":    5,
			"pre_delay":  100,
			"post_delay": 150,
			"pre_wait_freezes": map[string]any{
				"time":       1000,
				"target":     true,
				"threshold":  0.95,
				"method":     5,
				"rate_limit": 500,
				"timeout":    10000,
			},
			"post_wait_freezes": map[string]any{
				"time": 500,
			},
			"focus": map[string]any{
				"Node.Action.Succeeded": "{name} completed",
			},
			"attach": map[string]any{
				"custom_key": "custom_value",
			},
			"anchor": map[string]any{
				"MyAnchor":      "test_attributes",
				"AnotherAnchor": "test_attributes",
				"ClearedAnchor": "",
			},
		},
		"NodeA": map[string]any{},
		"NodeB": map[string]any{},
		"NodeC": map[string]any{
			"anchor": map[string]any{
				"AnchorX":       "NodeC",
				"ClearedAnchor": "",
			},
		},
		"ErrorHandler": map[string]any{},
	}
	ctx.OverridePipeline(raw)

	nodeData, err := ctx.GetNode("test_attributes")
	assert.NoError(a.t, err)
	assert.NotNil(a.t, nodeData)

	// Check recognition and action
	assert.Equal(a.t, RecognitionTypeDirectHit, nodeData.Recognition.Type)
	assert.Equal(a.t, ActionTypeClick, nodeData.Action.Type)

	// Check next list
	assert.Len(a.t, nodeData.Next, 3)
	assert.Equal(a.t, "NodeA", nodeData.Next[0].Name)
	assert.False(a.t, nodeData.Next[0].JumpBack)
	assert.Equal(a.t, "NodeB", nodeData.Next[1].Name)
	assert.True(a.t, nodeData.Next[1].JumpBack)
	assert.Equal(a.t, "AnchorX", nodeData.Next[2].Name)
	assert.True(a.t, nodeData.Next[2].Anchor)

	// Check timing properties
	assert.NotNil(a.t, nodeData.RateLimit)
	assert.Equal(a.t, int64(500), *nodeData.RateLimit)
	assert.NotNil(a.t, nodeData.Timeout)
	assert.Equal(a.t, int64(30000), *nodeData.Timeout)

	// Check on_error
	assert.Len(a.t, nodeData.OnError, 1)
	assert.Equal(a.t, "ErrorHandler", nodeData.OnError[0].Name)

	// Check boolean and numeric properties
	assert.True(a.t, nodeData.Inverse)
	assert.NotNil(a.t, nodeData.Enabled)
	assert.True(a.t, *nodeData.Enabled)
	assert.NotNil(a.t, nodeData.MaxHit)
	assert.Equal(a.t, uint64(5), *nodeData.MaxHit)

	// Check delays
	assert.NotNil(a.t, nodeData.PreDelay)
	assert.Equal(a.t, int64(100), *nodeData.PreDelay)
	assert.NotNil(a.t, nodeData.PostDelay)
	assert.Equal(a.t, int64(150), *nodeData.PostDelay)

	// Check wait freezes
	assert.NotNil(a.t, nodeData.PreWaitFreezes)
	assert.Equal(a.t, int64(1000), nodeData.PreWaitFreezes.Time.Milliseconds())
	assert.Equal(a.t, 0.95, nodeData.PreWaitFreezes.Threshold)
	assert.NotNil(a.t, nodeData.PostWaitFreezes)
	assert.Equal(a.t, int64(500), nodeData.PostWaitFreezes.Time.Milliseconds())

	// Check focus
	assert.NotNil(a.t, nodeData.Focus)

	// Check attach
	assert.NotNil(a.t, nodeData.Attach)
	assert.Equal(a.t, "custom_value", nodeData.Attach["custom_key"])

	// Check anchor (GetNodeData outputs anchor as object map)
	assert.Equal(a.t, map[string]string{
		"MyAnchor":      "test_attributes",
		"AnotherAnchor": "test_attributes",
		"ClearedAnchor": "",
	}, nodeData.Anchor)
}

func TestContext_GetNode(t *testing.T) {
	_, res, tasker := newContextTestContext(t)
	err := res.RegisterCustomAction("TestContext_GetNodeAct", &testContextGetNodeDataAct{t})
	require.NoError(t, err)

	pipeline := NewPipeline()
	launchNode := NewNode("launch").
		SetAction(ActCustom(CustomActionParam{CustomAction: "TestContext_GetNodeAct"}))
	pipeline.AddNode(launchNode)

	taskJob, err := tasker.PostTask(launchNode.Name, pipeline)
	require.NoError(t, err)
	got := taskJob.Wait().Success()
	require.True(t, got)
}

type testContextAccessorsAct struct {
	t *testing.T
}

func (a *testContextAccessorsAct) Run(ctx *Context, _ *CustomActionArg) bool {
	require.NotNil(a.t, ctx.GetTaskJob())
	require.NotNil(a.t, ctx.GetTasker())
	require.NotNil(a.t, ctx.Clone())
	return true
}

func TestContext_Accessors(t *testing.T) {
	_, res, tasker := newContextTestContext(t)
	const actionName = "TestContext_AccessorsAct"
	require.NoError(t, res.RegisterCustomAction(actionName, &testContextAccessorsAct{t}))
	pipeline := NewPipeline()
	pipeline.AddNode(NewNode(actionName).SetAction(ActCustom(CustomActionParam{CustomAction: actionName})))
	job, err := tasker.PostTask(actionName, pipeline)
	require.NoError(t, err)
	require.True(t, job.Wait().Success())
}

type testContextRunRecognitionDirectAct struct {
	results chan testContextRunRecognitionDirectResult
}

type testContextRunRecognitionDirectResult struct {
	imageAvailable bool
	imageErr       error
	detail         *RecognitionDetail
	err            error
}

func (a *testContextRunRecognitionDirectAct) Run(ctx *Context, _ *CustomActionArg) bool {
	img, err := ctx.GetTasker().GetController().CacheImage()
	result := testContextRunRecognitionDirectResult{imageAvailable: img != nil, imageErr: err}
	if err != nil || img == nil {
		a.results <- result
		return true
	}

	// Test RunRecognitionDirect with DirectHit recognition type
	result.detail, result.err = ctx.RunRecognitionDirect(RecognitionTypeDirectHit, &DirectHitParam{}, img)
	a.results <- result
	return true
}

func TestContext_RunRecognitionDirect(t *testing.T) {
	ctrl, res, tasker := newContextTestContext(t)
	screencapJob, err := ctrl.PostScreencap()
	require.NoError(t, err)
	require.True(t, screencapJob.Wait().Success())

	resultsCh := make(chan testContextRunRecognitionDirectResult, 1)
	err = res.RegisterCustomAction("TestContext_RunRecognitionDirectAct", &testContextRunRecognitionDirectAct{resultsCh})
	require.NoError(t, err)

	pipeline := NewPipeline()
	testContext_RunRecognitionDirectNode := NewNode("TestContext_RunRecognitionDirect").
		SetAction(ActCustom(CustomActionParam{CustomAction: "TestContext_RunRecognitionDirectAct"}))
	pipeline.AddNode(testContext_RunRecognitionDirectNode)

	taskJob, err := tasker.PostTask(testContext_RunRecognitionDirectNode.Name, pipeline)
	require.NoError(t, err)
	got := taskJob.Wait().Success()
	require.True(t, got)
	select {
	case result := <-resultsCh:
		require.NoError(t, result.imageErr)
		require.True(t, result.imageAvailable)
		require.NoError(t, result.err)
		require.NotNil(t, result.detail)
		require.True(t, result.detail.Hit)
	default:
		t.Fatal("custom action callback was not called")
	}
}

type testContextRunActionDirectAct struct {
	results chan testContextRunActionDirectResult
}

type testContextRunActionDirectResult struct {
	detail *ActionDetail
	err    error
}

func (a *testContextRunActionDirectAct) Run(ctx *Context, arg *CustomActionArg) bool {
	// Test RunActionDirect with Click action type
	clickParam := &ClickParam{
		Target: NewTargetRect(Rect{100, 100, 10, 10}),
	}
	detail, err := ctx.RunActionDirect(ActionTypeClick, clickParam, arg.Box, arg.RecognitionDetail)
	a.results <- testContextRunActionDirectResult{detail, err}
	return true
}

func TestContext_RunActionDirect(t *testing.T) {
	ctrl, res, tasker := newContextTestContext(t)
	screencapJob, err := ctrl.PostScreencap()
	require.NoError(t, err)
	require.True(t, screencapJob.Wait().Success())

	resultsCh := make(chan testContextRunActionDirectResult, 1)
	err = res.RegisterCustomAction("TestContext_RunActionDirectAct", &testContextRunActionDirectAct{resultsCh})
	require.NoError(t, err)

	pipeline := NewPipeline()
	testContext_RunActionDirectNode := NewNode("TestContext_RunActionDirect").
		SetAction(ActCustom(CustomActionParam{CustomAction: "TestContext_RunActionDirectAct"}))
	pipeline.AddNode(testContext_RunActionDirectNode)

	taskJob, err := tasker.PostTask(testContext_RunActionDirectNode.Name, pipeline)
	require.NoError(t, err)
	got := taskJob.Wait().Success()
	require.True(t, got)
	select {
	case result := <-resultsCh:
		require.NoError(t, result.err)
		require.NotNil(t, result.detail)
	default:
		t.Fatal("custom action callback was not called")
	}
}

type testContextWaitFreezesAct struct {
	t *testing.T
}

func (t testContextWaitFreezesAct) Run(ctx *Context, _ *CustomActionArg) bool {
	box := Rect{0, 0, 100, 100}

	// duration only: the static blank screen must report stable.
	err := ctx.WaitFreezes(100*time.Millisecond, &box, nil)
	require.NoError(t.t, err)

	// param.Time only, duration zero.
	err = ctx.WaitFreezes(0, &box, &WaitFreezesParam{Time: 100 * time.Millisecond})
	require.NoError(t.t, err)

	// duration and param.Time are mutually exclusive.
	err = ctx.WaitFreezes(100*time.Millisecond, &box, &WaitFreezesParam{Time: 100 * time.Millisecond})
	require.Error(t.t, err)

	// one of them must be non-zero.
	err = ctx.WaitFreezes(0, &box, nil)
	require.Error(t.t, err)

	// a param that cannot be marshaled fails before anything is waited.
	err = ctx.WaitFreezes(100*time.Millisecond, &box, &WaitFreezesParam{Target: NewTargetBool(false)})
	require.ErrorContains(t.t, err, "failed to marshal override")
	return true
}

func TestContext_WaitFreezes(t *testing.T) {
	_, res, tasker := newContextTestContext(t)
	err := res.RegisterCustomAction("TestContext_WaitFreezesAct", &testContextWaitFreezesAct{t})
	require.NoError(t, err)

	pipeline := NewPipeline()
	testContext_WaitFreezesNode := NewNode("TestContext_WaitFreezes").
		SetAction(ActCustom(CustomActionParam{CustomAction: "TestContext_WaitFreezesAct"}))
	pipeline.AddNode(testContext_WaitFreezesNode)

	taskJob, err := tasker.PostTask(testContext_WaitFreezesNode.Name, pipeline)
	require.NoError(t, err)
	got := taskJob.Wait().Success()
	require.True(t, got)
}

type testContextOverridePipelineEdgeAct struct {
	t *testing.T
}

func (t testContextOverridePipelineEdgeAct) Run(ctx *Context, _ *CustomActionArg) bool {
	pipeline := NewPipeline()
	testNode := NewNode("Test").
		SetAction(ActClick(ClickParam{Target: NewTargetRect(Rect{100, 100, 10, 10})}))
	pipeline.AddNode(testNode)

	require.NoError(t.t, ctx.OverridePipeline(pipeline))
	_, err := ctx.RunTask(testNode.Name)
	require.NoError(t.t, err)

	// nil override is a no-op and keeps the current override usable.
	require.NoError(t.t, ctx.OverridePipeline(nil))
	_, err = ctx.RunTask(testNode.Name)
	require.NoError(t.t, err)

	// the native API accepts JSON objects only; arrays are rejected.
	err = ctx.OverridePipeline(`[{"Test":{"action":"DoNothing"}}]`)
	require.Error(t.t, err)
	err = ctx.OverridePipeline([]map[string]any{{"Test": map[string]any{"action": "DoNothing"}}})
	require.Error(t.t, err)

	// the rejected overrides left the previous override intact.
	_, err = ctx.RunTask(testNode.Name)
	require.NoError(t.t, err)

	// a value that cannot be marshaled errors and leaves the override intact.
	err = ctx.OverridePipeline(func() {})
	require.Error(t.t, err)
	_, err = ctx.RunTask(testNode.Name)
	require.NoError(t.t, err)
	return true
}

type testContextOverrideNextEdgeTaskAct struct {
	runs *[]string
}

func (a *testContextOverrideNextEdgeTaskAct) Run(_ *Context, _ *CustomActionArg) bool {
	*a.runs = append(*a.runs, "TaskA")
	return true
}

type testContextOverrideNextEdgeAct struct {
	t    *testing.T
	runs *[]string
}

func (t testContextOverrideNextEdgeAct) Run(ctx *Context, _ *CustomActionArg) bool {
	pipeline := NewPipeline()
	testNode := NewNode("Test").
		SetNext([]NextItem{{Name: "TaskA"}})
	pipeline.AddNode(testNode)
	taskANode := NewNode("TaskA").
		SetAction(ActCustom(CustomActionParam{CustomAction: "TestContext_OverrideNextEdgeTaskAct"}))
	pipeline.AddNode(taskANode)

	err := ctx.OverridePipeline(pipeline)
	require.NoError(t.t, err)

	_, err = ctx.RunTask(testNode.Name)
	require.NoError(t.t, err)
	require.Len(t.t, *t.runs, 1)

	// an empty next list is valid and clears the node's next list.
	err = ctx.OverrideNext(testNode.Name, []NextItem{})
	require.NoError(t.t, err)
	err = ctx.OverrideNext(testNode.Name, nil)
	require.NoError(t.t, err)

	// TaskA must not run again after the next list was cleared.
	_, err = ctx.RunTask(testNode.Name)
	require.NoError(t.t, err)
	require.Len(t.t, *t.runs, 1)

	// unknown node names are rejected.
	err = ctx.OverrideNext("NoSuchNode", []NextItem{{Name: "TaskA"}})
	require.Error(t.t, err)
	return true
}

func TestContext_TaskEventCorrelation(t *testing.T) {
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
