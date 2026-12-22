package maa

import (
	"image"
	"image/color"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/store"
	"github.com/stretchr/testify/require"
)

func createResource(t *testing.T) *Resource {
	res, err := NewResource()
	require.NoError(t, err)
	require.NotNil(t, res)
	return res
}

// clearResourceEventually clears res, retrying through the native settle
// window. The native resource loader resets its running flag only on the
// worker's next loop after a load's completion is observable, so a Clear
// issued right after a completed load can be rejected once.
func clearResourceEventually(t *testing.T, res *Resource) {
	t.Helper()
	require.Eventually(t, func() bool { return res.Clear() == nil },
		jobConcurrencyTimeout, jobReapInterval/10)
}

func TestNewResource(t *testing.T) {
	res := createResource(t)
	res.Destroy()
}

func TestResource_InvalidJobCloseChecksLoader(t *testing.T) {
	res, err := NewResource()
	require.NoError(t, err)
	var idle atomic.Bool
	replaceNativeForTest(t, &native.MaaResourceStatus, func(uintptr, int64) int32 { return int32(StatusInvalid) })
	replaceNativeForTest(t, &native.MaaResourceClear, func(uintptr) bool { return idle.Load() })
	job := newJob(1, res.status, res.wait, res.state)
	require.Equal(t, StatusInvalid, job.Status())
	require.ErrorIs(t, res.Destroy(), ErrInUse)
	idle.Store(true)
	require.NoError(t, res.Destroy())
}

type testResourceTestRec struct {
	run func(*Context, *CustomRecognitionArg) (*CustomRecognitionResult, bool)
}

func (t *testResourceTestRec) Run(ctx *Context, arg *CustomRecognitionArg) (*CustomRecognitionResult, bool) {
	if t.run != nil {
		return t.run(ctx, arg)
	}
	return &CustomRecognitionResult{}, true
}

func TestResource_RegisterCustomRecognition(t *testing.T) {
	testCases := []struct {
		name      string
		newRunner func(*int32) CustomRecognitionRunner
	}{
		{
			name: "struct runner",
			newRunner: func(calls *int32) CustomRecognitionRunner {
				return &testResourceTestRec{
					run: func(_ *Context, _ *CustomRecognitionArg) (*CustomRecognitionResult, bool) {
						atomic.AddInt32(calls, 1)
						return &CustomRecognitionResult{
							Box:    Rect{10, 20, 30, 40},
							Detail: "struct runner",
						}, true
					},
				}
			},
		},
		{
			name: "func adapter",
			newRunner: func(calls *int32) CustomRecognitionRunner {
				return CustomRecognitionFunc(func(_ *Context, _ *CustomRecognitionArg) (*CustomRecognitionResult, bool) {
					atomic.AddInt32(calls, 1)
					return &CustomRecognitionResult{
						Box:    Rect{50, 60, 70, 80},
						Detail: "func adapter",
					}, true
				})
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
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

			var calls int32
			err = res.RegisterCustomRecognition("TestRec", tc.newRunner(&calls))
			require.NoError(t, err)

			pipeline := NewPipeline()
			node := NewNode("TestResource_RegisterCustomRecognition").
				SetRecognition(RecCustom(CustomRecognitionParam{CustomRecognition: "TestRec"}))
			pipeline.AddNode(node)

			taskJob, err := tasker.PostTask(node.Name, pipeline)
			require.NoError(t, err)
			got := taskJob.Wait().Success()
			require.True(t, got)
			require.NotZero(t, atomic.LoadInt32(&calls))
		})
	}
}

func TestResource_UnregisterCustomRecognition(t *testing.T) {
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

	err = res.RegisterCustomRecognition("TestRec", &testResourceTestRec{})
	require.NoError(t, err)

	pipeline := NewPipeline()
	testResource_UnregisterCustomRecognitionNode := NewNode("TestResource_UnregisterCustomRecognition").
		SetRecognition(RecCustom(CustomRecognitionParam{CustomRecognition: "TestRec"})).
		SetTimeout(0 * time.Second)
	pipeline.AddNode(testResource_UnregisterCustomRecognitionNode)

	taskJob, err := tasker.PostTask(testResource_UnregisterCustomRecognitionNode.Name, pipeline)
	require.NoError(t, err)
	got2 := taskJob.Wait().Success()
	require.True(t, got2)

	err = res.UnregisterCustomRecognition("TestRec")
	require.NoError(t, err)

	taskJob, err = tasker.PostTask(testResource_UnregisterCustomRecognitionNode.Name, pipeline)
	require.NoError(t, err)
	got4 := taskJob.Wait().Failure()
	require.True(t, got4)
}

func TestResource_ClearCustomRecognition(t *testing.T) {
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

	err = res.RegisterCustomRecognition("TestRec1", &testResourceTestRec{})
	require.NoError(t, err)
	err = res.RegisterCustomRecognition("TestRec2", &testResourceTestRec{})
	require.NoError(t, err)

	pipeline1 := NewPipeline()
	testResource_ClearCustomRecognitionNode1 := NewNode("TestResource_ClearCustomRecognition").
		SetRecognition(RecCustom(CustomRecognitionParam{CustomRecognition: "TestRec1"})).
		SetTimeout(0 * time.Second)
	pipeline1.AddNode(testResource_ClearCustomRecognitionNode1)

	pipeline2 := NewPipeline()
	testResource_ClearCustomRecognitionNode2 := NewNode("TestResource_ClearCustomRecognition").
		SetRecognition(RecCustom(CustomRecognitionParam{CustomRecognition: "TestRec2"})).
		SetTimeout(0 * time.Second)
	pipeline2.AddNode(testResource_ClearCustomRecognitionNode2)
	taskJob, err := tasker.PostTask(testResource_ClearCustomRecognitionNode1.Name, pipeline1)
	require.NoError(t, err)
	got3 := taskJob.Wait().Success()
	require.True(t, got3)
	taskJob, err = tasker.PostTask(testResource_ClearCustomRecognitionNode2.Name, pipeline2)
	require.NoError(t, err)
	got4 := taskJob.Wait().Success()
	require.True(t, got4)

	err = res.ClearCustomRecognition()
	require.NoError(t, err)

	taskJob, err = tasker.PostTask(testResource_ClearCustomRecognitionNode1.Name, pipeline1)
	require.NoError(t, err)
	got6 := taskJob.Wait().Failure()
	require.True(t, got6)
	taskJob, err = tasker.PostTask(testResource_ClearCustomRecognitionNode2.Name, pipeline2)
	require.NoError(t, err)
	got7 := taskJob.Wait().Failure()
	require.True(t, got7)
}

type testResourceTestAct struct {
	run func(*Context, *CustomActionArg) bool
}

func (t *testResourceTestAct) Run(ctx *Context, arg *CustomActionArg) bool {
	if t.run != nil {
		return t.run(ctx, arg)
	}
	return true
}

func TestResource_RegisterCustomAction(t *testing.T) {
	testCases := []struct {
		name      string
		newRunner func(*int32) CustomActionRunner
	}{
		{
			name: "struct runner",
			newRunner: func(calls *int32) CustomActionRunner {
				return &testResourceTestAct{
					run: func(_ *Context, _ *CustomActionArg) bool {
						atomic.AddInt32(calls, 1)
						return true
					},
				}
			},
		},
		{
			name: "func adapter",
			newRunner: func(calls *int32) CustomActionRunner {
				return CustomActionFunc(func(_ *Context, _ *CustomActionArg) bool {
					atomic.AddInt32(calls, 1)
					return true
				})
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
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

			var calls int32
			err = res.RegisterCustomAction("TestAct", tc.newRunner(&calls))
			require.NoError(t, err)

			pipeline := NewPipeline()
			node := NewNode("TestResource_RegisterCustomAction").
				SetAction(ActCustom(CustomActionParam{CustomAction: "TestAct"}))
			pipeline.AddNode(node)

			taskJob, err := tasker.PostTask(node.Name, pipeline)
			require.NoError(t, err)
			got := taskJob.Wait().Success()
			require.True(t, got)
			require.NotZero(t, atomic.LoadInt32(&calls))
		})
	}
}

func TestResource_UnregisterCustomAction(t *testing.T) {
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

	err = res.RegisterCustomAction("TestAct", &testResourceTestAct{})
	require.NoError(t, err)

	pipeline := NewPipeline()
	testResource_UnregisterCustomActionNode := NewNode("TestResource_UnregisterCustomAction").
		SetAction(ActCustom(CustomActionParam{CustomAction: "TestAct"}))
	pipeline.AddNode(testResource_UnregisterCustomActionNode)

	taskJob, err := tasker.PostTask(testResource_UnregisterCustomActionNode.Name, pipeline)
	require.NoError(t, err)
	got1 := taskJob.Wait().Success()
	require.True(t, got1)

	err = res.UnregisterCustomAction("TestAct")
	require.NoError(t, err)

	taskJob, err = tasker.PostTask(testResource_UnregisterCustomActionNode.Name, pipeline)
	require.NoError(t, err)
	got2 := taskJob.Wait().Failure()
	require.True(t, got2)
}

func TestResource_ClearCustomAction(t *testing.T) {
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

	err = res.RegisterCustomAction("TestAct1", &testResourceTestAct{})
	require.NoError(t, err)
	err = res.RegisterCustomAction("TestAct2", &testResourceTestAct{})
	require.NoError(t, err)

	pipeline1 := NewPipeline()
	testResource_ClearCustomActionNode1 := NewNode("TestResource_ClearCustomAction").
		SetAction(ActCustom(CustomActionParam{CustomAction: "TestAct1"}))
	pipeline1.AddNode(testResource_ClearCustomActionNode1)

	pipeline2 := NewPipeline()
	testResource_ClearCustomActionNode2 := NewNode("TestResource_ClearCustomAction").
		SetAction(ActCustom(CustomActionParam{CustomAction: "TestAct2"}))
	pipeline2.AddNode(testResource_ClearCustomActionNode2)

	taskJob, err := tasker.PostTask(testResource_ClearCustomActionNode1.Name, pipeline1)
	require.NoError(t, err)
	got1 := taskJob.Wait().Success()
	require.True(t, got1)
	taskJob, err = tasker.PostTask(testResource_ClearCustomActionNode2.Name, pipeline2)
	require.NoError(t, err)
	got2 := taskJob.Wait().Success()
	require.True(t, got2)

	err = res.ClearCustomAction()
	require.NoError(t, err)

	taskJob, err = tasker.PostTask(testResource_ClearCustomActionNode1.Name, pipeline1)
	require.NoError(t, err)
	got3 := taskJob.Wait().Failure()
	require.True(t, got3)
	taskJob, err = tasker.PostTask(testResource_ClearCustomActionNode2.Name, pipeline2)
	require.NoError(t, err)
	got4 := taskJob.Wait().Failure()
	require.True(t, got4)
}

func TestResource_PostBundle(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()
	resDir := "./test/data_set/PipelineSmoking/resource"
	bundleJob, err := res.PostBundle(resDir)
	require.NoError(t, err)
	isPathSet := bundleJob.Wait().Success()
	require.True(t, isPathSet)
}

func TestResource_PostBundleNativeInvalidID(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()

	replaceNativeForTest(t, &native.MaaResourcePostBundle, func(uintptr, string) int64 { return 0 })

	job, err := res.PostBundle("whatever")
	require.Error(t, err)
	require.NotNil(t, job)
	require.True(t, job.Failure())
	require.True(t, job.Done())
	require.ErrorIs(t, job.Error(), err)
}

func TestResource_PostPipelineNativeInvalidID(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()

	replaceNativeForTest(t, &native.MaaResourcePostPipeline, func(uintptr, string) int64 { return 0 })

	job, err := res.PostPipeline("whatever")
	require.Error(t, err)
	require.NotNil(t, job)
	require.True(t, job.Failure())
	require.True(t, job.Done())
	require.ErrorIs(t, job.Error(), err)
}

func TestResource_OverrideNext(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()
	resDir := "./test/data_set/PipelineSmoking/resource"
	bundleJob, err := res.PostBundle(resDir)
	require.NoError(t, err)
	isPathSet := bundleJob.Wait().Success()
	require.True(t, isPathSet)

	override := []NextItem{
		{Name: "StartGame"},
		{Name: "Sub_BackButton", JumpBack: true},
		{Name: "HomeFlag", Anchor: true},
	}
	err = res.OverrideNext("StartUp", override)
	require.NoError(t, err)

	node, err := res.GetNode("StartUp")
	require.NoError(t, err)
	require.NotNil(t, node)
	require.Len(t, node.Next, len(override))

	findNextItem := func(name string) NextItem {
		for _, item := range node.Next {
			if item.Name == name {
				return item
			}
		}
		require.FailNowf(t, "next item not found", "name=%s", name)
		return NextItem{}
	}

	startGame := findNextItem("StartGame")
	require.False(t, startGame.JumpBack)
	require.False(t, startGame.Anchor)

	backButton := findNextItem("Sub_BackButton")
	require.True(t, backButton.JumpBack)
	require.False(t, backButton.Anchor)

	homeFlag := findNextItem("HomeFlag")
	require.False(t, homeFlag.JumpBack)
	require.True(t, homeFlag.Anchor)
}

func TestResource_Clear(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()
	resDir := "./test/data_set/PipelineSmoking/resource"
	bundleJob, err := res.PostBundle(resDir)
	require.NoError(t, err)
	isPathSet := bundleJob.Wait().Success()
	require.True(t, isPathSet)
	// The completed loader may still be settling; retry the transient
	// rejection instead of failing on it.
	clearResourceEventually(t, res)
}

func TestResource_Loaded(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()
	resDir := "./test/data_set/PipelineSmoking/resource"
	bundleJob, err := res.PostBundle(resDir)
	require.NoError(t, err)
	isPathSet := bundleJob.Wait().Success()
	require.True(t, isPathSet)
	loaded := res.Loaded()
	require.True(t, loaded)
}

func TestResource_GetHash(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()
	resDir := "./test/data_set/PipelineSmoking/resource"
	bundleJob, err := res.PostBundle(resDir)
	require.NoError(t, err)
	isPathSet := bundleJob.Wait().Success()
	require.True(t, isPathSet)
	hash, err := res.GetHash()
	require.NoError(t, err)
	require.NotEqual(t, "0", hash)
}

func TestResource_GetNodeList(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()
	resDir := "./test/data_set/PipelineSmoking/resource"
	bundleJob, err := res.PostBundle(resDir)
	require.NoError(t, err)
	isPathSet := bundleJob.Wait().Success()
	require.True(t, isPathSet)
	taskList, err := res.GetNodeList()
	require.NoError(t, err)
	require.NotEmpty(t, taskList)
}

func TestResource_GetNode(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()
	resDir := "./test/data_set/PipelineSmoking/resource"
	bundleJob, err := res.PostBundle(resDir)
	require.NoError(t, err)
	isPathSet := bundleJob.Wait().Success()
	require.True(t, isPathSet)

	node, err := res.GetNode("StartGame")
	require.NoError(t, err)
	require.NotNil(t, node)
	require.NotNil(t, node.Recognition)
	require.NotNil(t, node.Action)
}

func TestResource_GetDefaultRecognitionParam(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()

	// Test getting default recognition parameters for DirectHit type
	param, err := res.GetDefaultRecognitionParam(RecognitionTypeDirectHit)
	require.NoError(t, err)
	require.NotNil(t, param)
	_, isDirectHit := param.(*DirectHitParam)
	require.True(t, isDirectHit, "param should be *NodeDirectHitParam")

	// Test getting default recognition parameters for OCR type
	param2, err := res.GetDefaultRecognitionParam(RecognitionTypeOCR)
	require.NoError(t, err)
	require.NotNil(t, param2)
	_, isOCR := param2.(*OCRParam)
	require.True(t, isOCR, "param2 should be *OCRParam")
}

func TestResource_GetDefaultActionParam(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()

	// Test getting default action parameters for Click type
	param, err := res.GetDefaultActionParam(ActionTypeClick)
	require.NoError(t, err)
	require.NotNil(t, param)
	_, isClick := param.(*ClickParam)
	require.True(t, isClick, "param should be *ClickParam")

	// Test getting default action parameters for DoNothing type
	param2, err := res.GetDefaultActionParam(ActionTypeDoNothing)
	require.NoError(t, err)
	require.NotNil(t, param2)
	_, isDoNothing := param2.(*DoNothingParam)
	require.True(t, isDoNothing, "param2 should be *DoNothingParam")

	// Test getting default action parameters for Screencap type
	param3, err := res.GetDefaultActionParam(ActionTypeScreencap)
	require.NoError(t, err)
	require.NotNil(t, param3)
	_, isScreencap := param3.(*ScreencapParam)
	require.True(t, isScreencap, "param3 should be *ScreencapParam")
}

type stubCustomRecognition struct {
	calls int32
}

func (s *stubCustomRecognition) Run(_ *Context, _ *CustomRecognitionArg) (*CustomRecognitionResult, bool) {
	atomic.AddInt32(&s.calls, 1)
	return &CustomRecognitionResult{
		Box:    Rect{1, 2, 3, 4},
		Detail: "stubCustomRecognition",
	}, true
}

// stubCustomAction is an action runner that counts invocations.
type stubCustomAction struct {
	calls int32
}

func (s *stubCustomAction) Run(_ *Context, _ *CustomActionArg) bool {
	atomic.AddInt32(&s.calls, 1)
	return true
}

// bindTaskerWithBlankControllerForTest builds a blank controller, connects it,
// and binds a fresh resource and tasker to it, mirroring the end-to-end
// registration tests in resource_test.go.
func bindTaskerWithBlankControllerForTest(t *testing.T) (*Resource, *Tasker) {
	t.Helper()
	ctrl := createBlankController(t)
	t.Cleanup(func() { require.NoError(t, ctrl.Destroy()) })
	connectJob, err := ctrl.PostConnect()
	require.NoError(t, err)
	isConnected := connectJob.Wait().Success()
	require.True(t, isConnected)

	res := createResource(t)
	t.Cleanup(func() { require.NoError(t, res.Destroy()) })

	tasker := createTasker(t)
	t.Cleanup(func() { require.NoError(t, tasker.Destroy()) })
	taskerBind(t, tasker, ctrl, res)
	return res, tasker
}

func TestResource_CustomRegistrationTransactions(t *testing.T) {
	res, err := NewResource()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, res.Destroy()) })
	for _, tc := range []struct {
		name       string
		register   func() error
		unregister func() error
		clear      func() error
		exists     func(uint64) bool
		stored     func() uint64
		stub       func(*testing.T, func(uintptr) bool, func() bool)
	}{
		{"Action", func() error {
			return res.RegisterCustomAction("test", CustomActionFunc(func(*Context, *CustomActionArg) bool { return true }))
		},
			func() error { return res.UnregisterCustomAction("test") }, res.ClearCustomAction,
			func(id uint64) bool {
				customActionRunnerCallbackAgentsMutex.RLock()
				defer customActionRunnerCallbackAgentsMutex.RUnlock()
				_, ok := customActionRunnerCallbackAgents[id]
				return ok
			},
			func() (id uint64) {
				store.ResStore.Update(res.handle, func(v *store.ResStoreValue) { id = v.CustomActionsCallbackID["test"] })
				return
			},
			func(t *testing.T, reg func(uintptr) bool, accept func() bool) {
				replaceNativeForTest(t, &native.MaaResourceRegisterCustomAction, func(_ uintptr, _ string, _ native.MaaCustomActionCallback, id uintptr) bool { return reg(id) })
				replaceNativeForTest(t, &native.MaaResourceUnregisterCustomAction, func(uintptr, string) bool { return accept() })
				replaceNativeForTest(t, &native.MaaResourceClearCustomAction, func(uintptr) bool { return accept() })
			}},
		{"Recognition", func() error {
			return res.RegisterCustomRecognition("test", CustomRecognitionFunc(func(*Context, *CustomRecognitionArg) (*CustomRecognitionResult, bool) { return nil, true }))
		},
			func() error { return res.UnregisterCustomRecognition("test") }, res.ClearCustomRecognition,
			func(id uint64) bool {
				customRecognitionRunnerCallbackAgentsMutex.RLock()
				defer customRecognitionRunnerCallbackAgentsMutex.RUnlock()
				_, ok := customRecognitionRunnerCallbackAgents[id]
				return ok
			},
			func() (id uint64) {
				store.ResStore.Update(res.handle, func(v *store.ResStoreValue) { id = v.CustomRecognizersCallbackID["test"] })
				return
			},
			func(t *testing.T, reg func(uintptr) bool, accept func() bool) {
				replaceNativeForTest(t, &native.MaaResourceRegisterCustomRecognition, func(_ uintptr, _ string, _ native.MaaCustomRecognitionCallback, id uintptr) bool { return reg(id) })
				replaceNativeForTest(t, &native.MaaResourceUnregisterCustomRecognition, func(uintptr, string) bool { return accept() })
				replaceNativeForTest(t, &native.MaaResourceClearCustomRecognition, func(uintptr) bool { return accept() })
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			accept := true
			var attempted uint64
			tc.stub(t, func(id uintptr) bool { attempted = uint64(id); return accept }, func() bool { return accept })
			require.NoError(t, tc.register())
			first := tc.stored()
			accept = false
			require.Error(t, tc.register())
			require.False(t, tc.exists(attempted))
			require.Error(t, tc.unregister())
			require.Error(t, tc.clear())
			require.Equal(t, first, tc.stored())
			require.True(t, tc.exists(first))
			accept = true
			require.NoError(t, tc.unregister())
			require.NoError(t, tc.unregister())
			require.Zero(t, tc.stored())
			require.False(t, tc.exists(first))
			require.NoError(t, tc.register())
			require.Equal(t, attempted, tc.stored())
			require.True(t, tc.exists(attempted))
			require.NoError(t, tc.clear())
			require.NoError(t, tc.clear())
			require.Zero(t, tc.stored())
			require.False(t, tc.exists(attempted))
		})
	}
}

func TestResource_DuplicateCustomRegistrationRejected(t *testing.T) {
	t.Run("SameNameRecognition", func(t *testing.T) {
		res, tasker := bindTaskerWithBlankControllerForTest(t)
		name := "DupRec"

		first := &stubCustomRecognition{}
		require.NoError(t, res.RegisterCustomRecognition(name, first))
		second := &stubCustomRecognition{}
		require.Error(t, res.RegisterCustomRecognition(name, second))

		pipeline := NewPipeline()
		node := NewNode(t.Name()).
			SetRecognition(RecCustom(CustomRecognitionParam{CustomRecognition: name}))
		pipeline.AddNode(node)

		taskJob, err := tasker.PostTask(node.Name, pipeline)
		require.NoError(t, err)
		require.True(t, taskJob.Wait().Success())
		require.NotZero(t, atomic.LoadInt32(&first.calls))
		require.Zero(t, atomic.LoadInt32(&second.calls))
	})

	t.Run("SameNameAction", func(t *testing.T) {
		res, tasker := bindTaskerWithBlankControllerForTest(t)
		name := "DupAct"

		first := &stubCustomAction{}
		require.NoError(t, res.RegisterCustomAction(name, first))
		second := &stubCustomAction{}
		require.Error(t, res.RegisterCustomAction(name, second))

		pipeline := NewPipeline()
		node := NewNode(t.Name()).
			SetAction(ActCustom(CustomActionParam{CustomAction: name}))
		pipeline.AddNode(node)

		taskJob, err := tasker.PostTask(node.Name, pipeline)
		require.NoError(t, err)
		require.True(t, taskJob.Wait().Success())
		require.NotZero(t, atomic.LoadInt32(&first.calls))
		require.Zero(t, atomic.LoadInt32(&second.calls))
	})

	t.Run("CrossCategory", func(t *testing.T) {
		res, tasker := bindTaskerWithBlankControllerForTest(t)
		name := "CrossKind"

		first := &stubCustomRecognition{}
		require.NoError(t, res.RegisterCustomRecognition(name, first))
		second := &stubCustomAction{}
		require.Error(t, res.RegisterCustomAction(name, second))

		pipeline := NewPipeline()
		node := NewNode(t.Name()).
			SetRecognition(RecCustom(CustomRecognitionParam{CustomRecognition: name}))
		pipeline.AddNode(node)

		taskJob, err := tasker.PostTask(node.Name, pipeline)
		require.NoError(t, err)
		require.True(t, taskJob.Wait().Success())
		require.NotZero(t, atomic.LoadInt32(&first.calls))
		require.Zero(t, atomic.LoadInt32(&second.calls))
	})
}

func TestResource_PostOcrModel(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()
	job, err := res.PostOcrModel("./test/data_set/PipelineSmoking/resource/model/ocr")
	require.NoError(t, err)
	require.True(t, job.Wait().Success())
}

func TestResource_PostImage(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()
	job, err := res.PostImage("./test/data_set/PipelineSmoking/resource/image/Awards/DailyBadge.png")
	require.NoError(t, err)
	require.True(t, job.Wait().Success())
}

func TestResource_PostOcrModelMissingPathFails(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()
	job, err := res.PostOcrModel("./test/data_set/definitely-missing-ocr-model")
	require.NoError(t, err)
	require.NotNil(t, job)
	require.True(t, job.Wait().Failure())
}

func TestResource_PostImageMissingPathFails(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()
	job, err := res.PostImage("./test/data_set/definitely-missing-image.png")
	require.NoError(t, err)
	require.NotNil(t, job)
	require.True(t, job.Wait().Failure())
}

func TestResource_PostOcrModelNativeInvalidID(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()

	replaceNativeForTest(t, &native.MaaResourcePostOcrModel, func(uintptr, string) int64 { return 0 })

	job, err := res.PostOcrModel("whatever")
	require.Error(t, err)
	require.NotNil(t, job)
	require.True(t, job.Failure())
	require.True(t, job.Done())
	require.ErrorIs(t, job.Error(), err)
}

func TestResource_PostImageNativeInvalidID(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()

	replaceNativeForTest(t, &native.MaaResourcePostImage, func(uintptr, string) int64 { return 0 })

	job, err := res.PostImage("whatever")
	require.Error(t, err)
	require.NotNil(t, job)
	require.True(t, job.Failure())
	require.True(t, job.Done())
	require.ErrorIs(t, job.Error(), err)
}

func TestResource_OverrideImage(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()

	img := image.NewRGBA(image.Rect(0, 0, 4, 2))
	img.Set(0, 0, color.RGBA{R: 0xFF, A: 0xFF})
	img.Set(1, 1, color.RGBA{G: 0xFF, A: 0xFF})
	img.Set(2, 1, color.RGBA{B: 0xFF, A: 0xFF})

	require.NoError(t, res.OverrideImage("OverrideImageSuccess", img))

	// Inputs the image buffer refuses to encode: a nil image (including a
	// typed-nil pointer) and an image with non-positive bounds.
	require.Error(t, res.OverrideImage("OverrideImageNil", nil))
	require.Error(t, res.OverrideImage("OverrideImageEmpty", image.NewRGBA(image.Rect(0, 0, 0, 0))))
}

func TestResource_GetNodeList_PreservesEmbeddedNUL(t *testing.T) {
	res := createResource(t)
	t.Cleanup(func() { require.NoError(t, res.Destroy()) })
	require.NoError(t, res.OverridePipeline(`{
		"node": {"recognition": "DirectHit"},
		"node\u0000first": {"recognition": "DirectHit"},
		"node\u0000second": {"recognition": "DirectHit"}
	}`))

	names, err := res.GetNodeList()
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"node", "node\x00first", "node\x00second"}, names)
}

func TestResource_OverridePipelineInputForms(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()

	require.NoError(t, res.OverridePipeline(`{"OverridePipelineStringForm": {"timeout": 20000}}`))
	require.NoError(t, res.OverridePipeline([]byte(`{"OverridePipelineBytesForm": {"timeout": 20000}}`)))
	require.NoError(t, res.OverridePipeline("{}"))

	// Only a JSON object keyed by node name is accepted.
	for _, invalid := range []any{"[]", "null", "42", nil} {
		require.Error(t, res.OverridePipeline(invalid))
	}
}

type resourceLoadingEvent struct {
	status EventStatus
	detail ResourceLoadingDetail
}

type resourceLoadingRecorder struct {
	mu     sync.Mutex
	events []resourceLoadingEvent
}

func (r *resourceLoadingRecorder) onLoading(status EventStatus, detail ResourceLoadingDetail) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, resourceLoadingEvent{status: status, detail: detail})
}

func (r *resourceLoadingRecorder) snapshot() []resourceLoadingEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]resourceLoadingEvent(nil), r.events...)
}

func TestResource_SinkTransactions(t *testing.T) {
	res, err := NewResource()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, res.Destroy()) })
	before := eventCallbackCount()
	entered, release := make(chan struct{}), make(chan struct{})
	unblock := jobConcurrencyRelease(release)
	defer unblock()
	var mu sync.Mutex
	registered := make(map[int64]uintptr)
	replaceNativeForTest(t, &native.MaaResourceAddSink, func(_ uintptr, _ native.MaaEventCallback, id uintptr) int64 {
		mu.Lock()
		registered[42] = id
		mu.Unlock()
		close(entered)
		<-release
		return 42
	})
	replaceNativeForTest(t, &native.MaaResourceClearSinks, func(uintptr) {
		mu.Lock()
		clear(registered)
		mu.Unlock()
	})
	replaceNativeForTest(t, &native.MaaResourceRemoveSink, func(_ uintptr, id int64) {
		mu.Lock()
		delete(registered, id)
		mu.Unlock()
	})
	addDone := make(chan int64, 1)
	go func() { addDone <- res.AddSink(nil) }()
	jobConcurrencyAwait(t, entered)
	clearStarted, clearDone := make(chan struct{}), make(chan struct{})
	go func() { close(clearStarted); res.ClearSinks(); close(clearDone) }()
	jobConcurrencyAwait(t, clearStarted)
	unblock()
	require.EqualValues(t, 42, jobConcurrencyAwait(t, addDone))
	jobConcurrencyAwait(t, clearDone)
	res.RemoveSink(42)
	res.RemoveSink(42)
	mu.Lock()
	remaining := len(registered)
	mu.Unlock()
	require.Zero(t, remaining)
	store.ResStore.Update(res.handle, func(v *store.ResStoreValue) { require.Empty(t, v.SinkIDToEventCallbackID) })
	require.Equal(t, before, eventCallbackCount())
}

func TestResource_ResourceLoadingSinkEvents(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()

	recorder := &resourceLoadingRecorder{}
	sinkId := res.OnResourceLoading(recorder.onLoading)
	require.NotZero(t, sinkId)

	resDir := "./test/data_set/PipelineSmoking/resource"
	bundleJob, err := res.PostBundle(resDir)
	require.NoError(t, err)
	require.True(t, bundleJob.Wait().Success())

	// The loader thread may deliver the terminal event just after the job
	// status turns terminal; await the events instead of assuming ordering.
	var startingDetail, succeededDetail ResourceLoadingDetail
	require.Eventually(t, func() bool {
		starting, succeeded := false, false
		for _, ev := range recorder.snapshot() {
			switch ev.status {
			case EventStatusStarting:
				starting, startingDetail = true, ev.detail
			case EventStatusSucceeded:
				succeeded, succeededDetail = true, ev.detail
			}
		}
		return starting && succeeded
	}, jobConcurrencyTimeout, 5*time.Millisecond)

	events := recorder.snapshot()
	require.Len(t, events, 2)
	for _, detail := range []ResourceLoadingDetail{startingDetail, succeededDetail} {
		require.Greater(t, detail.ResID, int64(0))
		require.Equal(t, "Bundle", detail.Type)
		require.True(t, strings.HasSuffix(detail.Path, "test/data_set/PipelineSmoking/resource"),
			"path %q should end with the posted bundle directory", detail.Path)
	}

	// A sink removed before any load never sees later events; a fresh
	// resource avoids the loader's post-completion settle window.
	removed := &resourceLoadingRecorder{}
	res2 := createResource(t)
	defer res2.Destroy()
	removedSink := res2.OnResourceLoading(removed.onLoading)
	require.NotZero(t, removedSink)
	res2.RemoveSink(removedSink)

	removedJob, err := res2.PostBundle(resDir)
	require.NoError(t, err)
	require.True(t, removedJob.Wait().Success())
	require.Empty(t, removed.snapshot())
}

func TestResource_GetCustomRegistrationLists(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()

	recs, err := res.GetCustomRecognitionList()
	require.NoError(t, err)
	require.Empty(t, recs)
	acts, err := res.GetCustomActionList()
	require.NoError(t, err)
	require.Empty(t, acts)

	require.NoError(t, res.RegisterCustomRecognition("ListRec1", &stubCustomRecognition{}))
	require.NoError(t, res.RegisterCustomRecognition("ListRec2", &stubCustomRecognition{}))
	require.NoError(t, res.RegisterCustomAction("ListAct1", &stubCustomAction{}))
	require.NoError(t, res.RegisterCustomAction("ListAct2", &stubCustomAction{}))

	recs, err = res.GetCustomRecognitionList()
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"ListRec1", "ListRec2"}, recs)
	acts, err = res.GetCustomActionList()
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"ListAct1", "ListAct2"}, acts)

	require.NoError(t, res.UnregisterCustomRecognition("ListRec1"))
	recs, err = res.GetCustomRecognitionList()
	require.NoError(t, err)
	require.Equal(t, []string{"ListRec2"}, recs)
	require.NoError(t, res.ClearCustomRecognition())
	recs, err = res.GetCustomRecognitionList()
	require.NoError(t, err)
	require.Empty(t, recs)

	require.NoError(t, res.UnregisterCustomAction("ListAct1"))
	acts, err = res.GetCustomActionList()
	require.NoError(t, err)
	require.Equal(t, []string{"ListAct2"}, acts)
	require.NoError(t, res.ClearCustomAction())
	acts, err = res.GetCustomActionList()
	require.NoError(t, err)
	require.Empty(t, acts)
}

func TestResource_GetNodeJSONUnknownName(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()
	resDir := "./test/data_set/PipelineSmoking/resource"
	bundleJob, err := res.PostBundle(resDir)
	require.NoError(t, err)
	require.True(t, bundleJob.Wait().Success())

	_, err = res.GetNodeJSON("NoSuchNodeAnywhere")
	require.Error(t, err)
}

func TestResource_GetHashWithoutLoadedContent(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()
	_, err := res.GetHash()
	require.Error(t, err)
}

func TestResource_OverrideNextUnknownNode(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()

	name := "UnknownNodeCreatedByOverride"
	require.NoError(t, res.OverrideNext(name, []NextItem{{Name: "a"}}))

	nodes, err := res.GetNodeList()
	require.NoError(t, err)
	require.Contains(t, nodes, name)

	node, err := res.GetNode(name)
	require.NoError(t, err)
	require.Len(t, node.Next, 1)
	require.Equal(t, "a", node.Next[0].Name)

	// An empty next list clears the node's next list.
	require.NoError(t, res.OverrideNext(name, nil))
	node, err = res.GetNode(name)
	require.NoError(t, err)
	require.Empty(t, node.Next)
}

func TestResource_UnregisterUnknownCustomNameNoOp(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()
	require.NoError(t, res.UnregisterCustomAction("NeverRegisteredAction"))
	require.NoError(t, res.UnregisterCustomRecognition("NeverRegisteredRecognition"))
}

func TestResource_RegisterNilCustomRunnerRejected(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()

	require.ErrorContains(t, res.RegisterCustomAction("NilAction", nil), "nil")
	require.ErrorContains(t, res.RegisterCustomAction("NilAction", CustomActionFunc(nil)), "nil")
	require.ErrorContains(t, res.RegisterCustomRecognition("NilRecognition", nil), "nil")
	require.ErrorContains(t, res.RegisterCustomRecognition("NilRecognition", CustomRecognitionFunc(nil)), "nil")

	acts, err := res.GetCustomActionList()
	require.NoError(t, err)
	require.Empty(t, acts)
	recs, err := res.GetCustomRecognitionList()
	require.NoError(t, err)
	require.Empty(t, recs)
}

func TestResource_GetLoadDetailDiagnostics(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()
	missing := filepath.Join(t.TempDir(), "absent")
	job, err := res.PostBundle(missing)
	require.NoError(t, err)
	require.True(t, job.Wait().Failure())
	detail, err := res.GetLoadDetail(job.ID())
	require.NoError(t, err)
	require.Equal(t, job.ID(), detail.ResID)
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

func TestResource_ConfigureWeChatOCRRejectsEmptyEncoding(t *testing.T) {
	// A custom encoder may legally return no bytes. Pass an empty buffer to
	// the native option would be invalid, so the wrapper reports it instead.
	resetJSONCodecForTest(t)
	SetJSONEncoder(func(any) ([]byte, error) { return nil, nil })

	res := createResource(t)
	defer res.Destroy()
	err := res.ConfigureWeChatOCR(WeChatOCRConfig{})
	require.ErrorContains(t, err, "no bytes")
}

func TestResource_UnregisterWithoutGoCallbackID(t *testing.T) {
	testCases := []struct {
		name               string
		registerExternal   func(uintptr, string) bool
		unregister         func(*Resource, string) error
		list               func(*Resource) ([]string, error)
		nativeList         *func(uintptr, uintptr) bool
		unregisterExternal func(uintptr, string) bool
	}{
		{
			name: "Recognition",
			registerExternal: func(handle uintptr, name string) bool {
				return native.MaaResourceRegisterCustomRecognition(handle, name, _MaaCustomRecognitionCallbackAgent, 0)
			},
			unregister:         (*Resource).UnregisterCustomRecognition,
			list:               (*Resource).GetCustomRecognitionList,
			nativeList:         &native.MaaResourceGetCustomRecognitionList,
			unregisterExternal: native.MaaResourceUnregisterCustomRecognition,
		},
		{
			name: "Action",
			registerExternal: func(handle uintptr, name string) bool {
				return native.MaaResourceRegisterCustomAction(handle, name, _MaaCustomActionCallbackAgent, 0)
			},
			unregister:         (*Resource).UnregisterCustomAction,
			list:               (*Resource).GetCustomActionList,
			nativeList:         &native.MaaResourceGetCustomActionList,
			unregisterExternal: native.MaaResourceUnregisterCustomAction,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			res := createResource(t)
			t.Cleanup(func() { require.NoError(t, res.Destroy()) })

			t.Run("UnknownName", func(t *testing.T) {
				require.NoError(t, tc.unregister(res, "MissingExternalCallback"))
			})

			t.Run("ListFailure", func(t *testing.T) {
				replaceNativeForTest(t, tc.nativeList, func(uintptr, uintptr) bool { return false })
				require.Error(t, tc.unregister(res, "UnconfirmedExternalCallback"))
			})

			t.Run("ExternalRegistration", func(t *testing.T) {
				name := "External" + tc.name
				// Register directly in native code, without a Go callback ID.
				// This test never invokes the callback.
				require.True(t, tc.registerExternal(res.handle, name))
				t.Cleanup(func() { require.True(t, tc.unregisterExternal(res.handle, name)) })
				names, err := tc.list(res)
				require.NoError(t, err)
				require.Contains(t, names, name)

				require.Error(t, tc.unregister(res, name))

				names, err = tc.list(res)
				require.NoError(t, err)
				require.Contains(t, names, name)
			})
		})
	}
}

type resourceOptionCall struct {
	key     native.MaaResOption
	value   int32
	valSize uint64
}

// stubResourceSetOption replaces native.MaaResourceSetOption with a recorder
// returning ok, appending every call to the slice pointed to by calls.
func stubResourceSetOption(t *testing.T, calls *[]resourceOptionCall, ok bool) {
	t.Helper()
	replaceNativeForTest(t, &native.MaaResourceSetOption, func(_ uintptr, key native.MaaResOption, value unsafe.Pointer, valSize uint64) bool {
		var recorded int32
		if value != nil && valSize == uint64(unsafe.Sizeof(recorded)) {
			recorded = *(*int32)(value)
		}
		*calls = append(*calls, resourceOptionCall{key: key, value: recorded, valSize: valSize})
		return ok
	})
}

// inferenceOptionValSize is the ABI value size every inference option must
// report: both MaaInferenceDevice and MaaInferenceExecutionProvider are
// int32-sized in MaaDef.h.
var inferenceOptionValSize = uint64(unsafe.Sizeof(native.MaaInferenceDevice_Auto))

func TestResource_UseExecutionProviderOptionSequence(t *testing.T) {
	testCases := []struct {
		name string
		use  func(*Resource) error
		want []resourceOptionCall
	}{
		{
			name: "UseCPU",
			use:  func(r *Resource) error { return r.UseCPU() },
			want: []resourceOptionCall{
				{
					key:     native.MaaResOption_InferenceExecutionProvider,
					value:   int32(native.MaaInferenceExecutionProvider_CPU),
					valSize: inferenceOptionValSize,
				},
				{
					key:     native.MaaResOption_InferenceDevice,
					value:   int32(native.MaaInferenceDevice_CPU),
					valSize: inferenceOptionValSize,
				},
			},
		},
		{
			name: "UseDirectml",
			use:  func(r *Resource) error { return r.UseDirectml(InferenceDevice0) },
			want: []resourceOptionCall{
				{
					key:     native.MaaResOption_InferenceExecutionProvider,
					value:   int32(native.MaaInferenceExecutionProvider_DirectML),
					valSize: inferenceOptionValSize,
				},
				{
					key:     native.MaaResOption_InferenceDevice,
					value:   int32(InferenceDevice0),
					valSize: inferenceOptionValSize,
				},
			},
		},
		{
			name: "UseWebgpu",
			use:  func(r *Resource) error { return r.UseWebgpu(InferenceDevice1) },
			want: []resourceOptionCall{
				{
					key:     native.MaaResOption_InferenceExecutionProvider,
					value:   int32(native.MaaInferenceExecutionProvider_WebGPU),
					valSize: inferenceOptionValSize,
				},
				{
					key:     native.MaaResOption_InferenceDevice,
					value:   int32(InferenceDevice1),
					valSize: inferenceOptionValSize,
				},
			},
		},
		{
			name: "UseNcnn",
			use:  func(r *Resource) error { return r.UseNcnn() },
			want: []resourceOptionCall{
				{
					key:     native.MaaResOption_InferenceExecutionProvider,
					value:   int32(native.MaaInferenceExecutionProvider_NCNN),
					valSize: inferenceOptionValSize,
				},
				{
					key:     native.MaaResOption_InferenceDevice,
					value:   int32(native.MaaInferenceDevice_CPU),
					valSize: inferenceOptionValSize,
				},
			},
		},
		{
			name: "UseAutoExecutionProvider",
			use:  func(r *Resource) error { return r.UseAutoExecutionProvider() },
			want: []resourceOptionCall{
				{
					key:     native.MaaResOption_InferenceExecutionProvider,
					value:   int32(native.MaaInferenceExecutionProvider_Auto),
					valSize: inferenceOptionValSize,
				},
				{
					key:     native.MaaResOption_InferenceDevice,
					value:   int32(native.MaaInferenceDevice_Auto),
					valSize: inferenceOptionValSize,
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			res := createResource(t)
			defer res.Destroy()

			var calls []resourceOptionCall
			stubResourceSetOption(t, &calls, true)

			require.NoError(t, tc.use(res))
			require.Equal(t, tc.want, calls)
		})
	}
}

// TestInferenceDeviceConstantsABI pins the inference device ABI to the values
// declared in deps/include/MaaFramework/MaaDef.h (MaaInferenceDeviceEnum) so
// accidental renumbering of the Go wrappers breaks the build here first.
func TestInferenceDeviceConstantsABI(t *testing.T) {
	require.EqualValues(t, -1, InferenceDeviceAuto)
	require.EqualValues(t, 0, InferenceDevice0)
	require.EqualValues(t, 1, InferenceDevice1)
	require.EqualValues(t, -2, native.MaaInferenceDevice_CPU)
	require.Equal(t, uint64(4), inferenceOptionValSize, "MaaInferenceDevice must stay int32-sized")
}

// TestInferenceExecutionProviderConstantsABI pins the provider values to
// MaaInferenceExecutionProviderEnum in MaaDef.h so a renumbered or dropped
// wrapper value is caught here. Value 3 (CoreML) is intentionally absent: the
// gap is declared in config.ci.yaml under constant_exclusions, so CUDA must
// stay at 4 and WebGPU at 5.
func TestInferenceExecutionProviderConstantsABI(t *testing.T) {
	require.EqualValues(t, 0, native.MaaInferenceExecutionProvider_Auto)
	require.EqualValues(t, 1, native.MaaInferenceExecutionProvider_CPU)
	require.EqualValues(t, 2, native.MaaInferenceExecutionProvider_DirectML)
	require.EqualValues(t, 4, native.MaaInferenceExecutionProvider_CUDA)
	require.EqualValues(t, 5, native.MaaInferenceExecutionProvider_WebGPU)
	require.EqualValues(t, 6, native.MaaInferenceExecutionProvider_NCNN)
}

func TestResource_UseNcnnOptionFailures(t *testing.T) {
	for _, tc := range []struct {
		name  string
		key   native.MaaResOption
		calls int
	}{
		{name: "provider", key: native.MaaResOption_InferenceExecutionProvider, calls: 1},
		{name: "device", key: native.MaaResOption_InferenceDevice, calls: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resource := createResource(t)
			defer destroyEventually(t, resource)
			var calls []native.MaaResOption
			replaceNativeForTest(t, &native.MaaResourceSetOption, func(_ uintptr, key native.MaaResOption, _ unsafe.Pointer, _ uint64) bool {
				calls = append(calls, key)
				return key != tc.key
			})
			require.Error(t, resource.UseNcnn())
			require.Len(t, calls, tc.calls)
			require.Equal(t, tc.key, calls[len(calls)-1])
		})
	}
}

func TestResource_UseNcnnUnsupportedDesktopBuild(t *testing.T) {
	if runtime.GOOS == "android" {
		t.Skip("NCNN support depends on the Android library build")
	}
	resource := createResource(t)
	defer destroyEventually(t, resource)
	require.Error(t, resource.UseNcnn())
}

func TestResource_UseExecutionProviderNativeFailure(t *testing.T) {
	res := createResource(t)
	defer res.Destroy()

	var calls []resourceOptionCall
	stubResourceSetOption(t, &calls, false)

	require.Error(t, res.UseCPU())
	require.NotEmpty(t, calls)
}

// TestResource_UseExecutionProviderAcceptsEveryProvider drives each provider
// through the real library, covering the full handle/option/ABI path that the
// stubbed sequence test bypasses. Selecting a provider does not require the
// hardware to support it; loading a model is what falls back to CPU.
// NCNN is excluded here because desktop libraries reject it at option setting.
//
// This is not a value check: MaaResourceSetOption stores the provider without
// validating it against MaaInferenceExecutionProviderEnum (setting WebGPU to a
// bogus 9 still succeeds). The Go-to-MaaDef.h value correspondence is pinned by
// TestInferenceExecutionProviderConstantsABI, and the header side by
// tools/api-check.
func TestResource_UseExecutionProviderAcceptsEveryProvider(t *testing.T) {
	providers := []struct {
		name string
		use  func(*Resource) error
	}{
		{"Auto", func(r *Resource) error { return r.UseAutoExecutionProvider() }},
		{"CPU", func(r *Resource) error { return r.UseCPU() }},
		{"DirectML", func(r *Resource) error { return r.UseDirectml(InferenceDevice0) }},
		{"WebGPU", func(r *Resource) error { return r.UseWebgpu(InferenceDevice0) }},
	}

	for _, provider := range providers {
		t.Run(provider.name, func(t *testing.T) {
			res := createResource(t)
			defer res.Destroy()

			require.NoError(t, provider.use(res))
		})
	}
}
