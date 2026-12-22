package maa

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type testActionDetailFromActionAct struct {
	results chan []testActionDetailResult
}

type testActionDetailResult struct {
	name       string
	actionType ActionType
	detail     *ActionDetail
	err        error
}

func (a *testActionDetailFromActionAct) Run(ctx *Context, arg *CustomActionArg) bool {
	type testCase struct {
		name       string
		actionType ActionType
		param      ActionParam
	}

	testCases := []testCase{
		{
			name:       "click",
			actionType: ActionTypeClick,
			param: &ClickParam{
				Target:  NewTargetRect(Rect{100, 100, 10, 10}),
				Contact: 1,
			},
		},
		{
			name:       "long_press",
			actionType: ActionTypeLongPress,
			param: &LongPressParam{
				Target:   NewTargetRect(Rect{120, 110, 10, 10}),
				Duration: durationPointer(1500 * time.Millisecond),
				Contact:  2,
			},
		},
		{
			name:       "swipe",
			actionType: ActionTypeSwipe,
			param: &SwipeParam{
				Begin:     NewTargetRect(Rect{100, 100, 10, 10}),
				End:       []Target{NewTargetRect(Rect{200, 200, 10, 10})},
				Duration:  []time.Duration{300 * time.Millisecond},
				EndHold:   []time.Duration{50 * time.Millisecond},
				OnlyHover: true,
				Contact:   1,
			},
		},
		{
			name:       "multi_swipe",
			actionType: ActionTypeMultiSwipe,
			param: &MultiSwipeParam{
				Swipes: []MultiSwipeItem{
					{
						Starting:  0,
						Begin:     NewTargetRect(Rect{300, 300, 10, 10}),
						End:       []Target{NewTargetRect(Rect{320, 320, 10, 10})},
						Duration:  []time.Duration{200 * time.Millisecond},
						EndHold:   []time.Duration{20 * time.Millisecond},
						OnlyHover: true,
						Contact:   0,
					},
					{
						Starting:  100 * time.Millisecond,
						Begin:     NewTargetRect(Rect{400, 400, 10, 10}),
						End:       []Target{NewTargetRect(Rect{420, 420, 10, 10})},
						Duration:  []time.Duration{300 * time.Millisecond},
						EndHold:   []time.Duration{40 * time.Millisecond},
						OnlyHover: false,
						Contact:   1,
					},
				},
			},
		},
		{
			name:       "click_key",
			actionType: ActionTypeClickKey,
			param: &ClickKeyParam{
				Key: []int{4, 5},
			},
		},
		{
			name:       "key_down",
			actionType: ActionTypeKeyDown,
			param: &KeyDownParam{
				Key: 4,
			},
		},
		{
			name:       "key_up",
			actionType: ActionTypeKeyUp,
			param: &KeyUpParam{
				Key: 4,
			},
		},
		{
			name:       "long_press_key",
			actionType: ActionTypeLongPressKey,
			param: &LongPressKeyParam{
				Key:      []int{24},
				Duration: durationPointer(800 * time.Millisecond),
			},
		},
		{
			name:       "input_text",
			actionType: ActionTypeInputText,
			param: &InputTextParam{
				InputText: "Hello",
			},
		},
		{
			name:       "start_app",
			actionType: ActionTypeStartApp,
			param: &StartAppParam{
				Package: "com.android.settings",
			},
		},
		{
			name:       "stop_app",
			actionType: ActionTypeStopApp,
			param: &StopAppParam{
				Package: "com.android.settings",
			},
		},
		{
			name:       "scroll",
			actionType: ActionTypeScroll,
			param: &ScrollParam{
				Target: NewTargetRect(Rect{100, 100, 10, 10}),
				Dx:     120,
				Dy:     -240,
			},
		},
		{
			name:       "screencap",
			actionType: ActionTypeScreencap,
			param: &ScreencapParam{
				Filename: "test_capture",
				Format:   "jpg",
				Quality:  85,
			},
		},
		{
			name:       "touch_down",
			actionType: ActionTypeTouchDown,
			param: &TouchDownParam{
				Target:   NewTargetRect(Rect{50, 60, 10, 10}),
				Pressure: 500,
				Contact:  0,
			},
		},
		{
			name:       "touch_move",
			actionType: ActionTypeTouchMove,
			param: &TouchMoveParam{
				Target:   NewTargetRect(Rect{70, 80, 10, 10}),
				Pressure: 700,
				Contact:  0,
			},
		},
		{
			name:       "touch_up",
			actionType: ActionTypeTouchUp,
			param: &TouchUpParam{
				Contact: 0,
			},
		},
	}

	results := make([]testActionDetailResult, 0, len(testCases))
	for _, tc := range testCases {
		detail, err := ctx.RunActionDirect(tc.actionType, tc.param, arg.Box, arg.RecognitionDetail)
		results = append(results, testActionDetailResult{name: tc.name, actionType: tc.actionType, detail: detail, err: err})
	}
	a.results <- results

	return true
}

func requireActionResultMatchesRaw(t *testing.T, detail *ActionDetail) {
	t.Helper()
	require.NotNil(t, detail)
	require.NotNil(t, detail.Result)

	resultJSON, err := json.Marshal(detail.Result.Value())
	require.NoError(t, err)
	resultMap := map[string]any{}
	require.NoError(t, json.Unmarshal(resultJSON, &resultMap))

	rawDetail := map[string]any{}
	require.NoError(t, json.Unmarshal([]byte(detail.DetailJson), &rawDetail))

	for key, rawVal := range rawDetail {
		resultVal, ok := resultMap[key]
		require.True(t, ok, "result missing key: %s", key)
		require.Equal(t, rawVal, resultVal)
	}
}

func TestActionDetail_ResultMatchesRaw(t *testing.T) {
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

	resultsCh := make(chan []testActionDetailResult, 1)
	err = res.RegisterCustomAction("TestActionDetail_ResultMatchesRawAct", &testActionDetailFromActionAct{resultsCh})
	require.NoError(t, err)

	pipeline := NewPipeline()
	testNode := NewNode("TestActionDetail_ResultMatchesRaw").
		SetAction(ActCustom(CustomActionParam{CustomAction: "TestActionDetail_ResultMatchesRawAct"}))
	pipeline.AddNode(testNode)

	taskJob, err := tasker.PostTask(testNode.Name, pipeline)
	require.NoError(t, err)
	got := taskJob.Wait().Success()
	require.True(t, got)

	select {
	case results := <-resultsCh:
		for _, result := range results {
			t.Run(result.name, func(t *testing.T) {
				require.NoError(t, result.err)
				require.NotNil(t, result.detail)
				require.NotEmpty(t, result.detail.DetailJson)
				require.NotNil(t, result.detail.Result)
				require.Equal(t, result.actionType, result.detail.Result.Type())
				requireActionResultMatchesRaw(t, result.detail)
				if result.actionType == ActionTypeScreencap {
					screencap, ok := result.detail.Result.AsScreencap()
					require.True(t, ok)
					require.NotNil(t, screencap)
					require.NotEmpty(t, screencap.Filepath)
					require.Equal(t, "jpg", screencap.Format)
					require.Equal(t, 85, screencap.Quality)
					require.True(t, screencap.Success)
				}
			})
		}
	default:
		t.Fatal("custom action callback was not called")
	}
}

func TestPoint_UnmarshalJSON_Forms(t *testing.T) {
	t.Run("array and string forms", func(t *testing.T) {
		var fromArray Point
		require.NoError(t, json.Unmarshal([]byte(`[1,2]`), &fromArray))
		require.Equal(t, Point{1, 2}, fromArray)
		require.Equal(t, 1, fromArray.X())
		require.Equal(t, 2, fromArray.Y())

		var fromString Point
		require.NoError(t, json.Unmarshal([]byte(`"[1, 2]"`), &fromString))
		require.Equal(t, Point{1, 2}, fromString)
	})

	t.Run("invalid forms are rejected", func(t *testing.T) {
		for _, input := range []string{
			`[1]`, `[1,2,3]`, `["a","b"]`, `5`, `"abc"`, `"[1]"`, `"[1,2,3]"`,
		} {
			var p Point
			require.Error(t, json.Unmarshal([]byte(input), &p), "input %s", input)
		}
	})
}

func TestParseSwipeEndPoints_Forms(t *testing.T) {
	t.Run("accepted forms", func(t *testing.T) {
		cases := []struct {
			input string
			want  []Point
		}{
			{`[[1,2],[3,4]]`, []Point{{1, 2}, {3, 4}}},
			{`[1,2]`, []Point{{1, 2}}},
			{`"[1, 2]"`, []Point{{1, 2}}},
			{`"[[1,2],[3,4]]"`, []Point{{1, 2}, {3, 4}}},
			{`[]`, []Point{}},
		}
		for _, tc := range cases {
			points, err := parseSwipeEndPoints(json.RawMessage(tc.input))
			require.NoError(t, err, "input %s", tc.input)
			require.Equal(t, tc.want, points)
		}
	})

	t.Run("invalid forms are rejected", func(t *testing.T) {
		for _, input := range []string{
			`[1]`, `[1,2,3]`, `[[1,2],[3]]`, `[[1,"a"]]`, `["a","b"]`, `3`, `"abc"`, `"[1]"`,
		} {
			_, err := parseSwipeEndPoints(json.RawMessage(input))
			require.Error(t, err, "input %s", input)
		}
	})
}

func TestSwipeActionResult_EndRoundTrip(t *testing.T) {
	encodedEnd := func(t *testing.T, result *SwipeActionResult) string {
		t.Helper()
		encoded, err := json.Marshal(result)
		require.NoError(t, err)
		var wire struct {
			End json.RawMessage `json:"end"`
		}
		require.NoError(t, json.Unmarshal(encoded, &wire))
		return string(wire.End)
	}

	t.Run("decoded end re-encodes verbatim", func(t *testing.T) {
		var result SwipeActionResult
		require.NoError(t, json.Unmarshal([]byte(`{"begin":[1,2],"end":[[3,4],[5,6]]}`), &result))
		require.Equal(t, []Point{{3, 4}, {5, 6}}, result.End)
		require.JSONEq(t, "[[3,4],[5,6]]", encodedEnd(t, &result))
	})

	t.Run("single point end form is preserved verbatim", func(t *testing.T) {
		var result SwipeActionResult
		require.NoError(t, json.Unmarshal([]byte(`{"end":[3,4]}`), &result))
		require.Equal(t, []Point{{3, 4}}, result.End)
		require.JSONEq(t, "[3,4]", encodedEnd(t, &result))
	})

	t.Run("constructed result encodes end as a point list", func(t *testing.T) {
		result := SwipeActionResult{End: []Point{{3, 4}, {5, 6}}}
		require.JSONEq(t, "[[3,4],[5,6]]", encodedEnd(t, &result))
	})

	t.Run("malformed detail leaves the destination unchanged", func(t *testing.T) {
		var before SwipeActionResult
		require.NoError(t, json.Unmarshal([]byte(
			`{"begin":[9,8],"end":[7,6],"end_hold":[5],"duration":[4],"only_hover":true,"starting":3,"contact":2,"pressure":1}`),
			&before))
		require.Equal(t, []Point{{7, 6}}, before.End)

		for _, input := range []string{
			`{"begin":[1,2],"end":[["bad"]]}`, // end parse fails after wire decode
			`{"begin":"bad","end":[]}`,        // wire decode fails
		} {
			result := before
			require.Error(t, json.Unmarshal([]byte(input), &result), "input %s", input)
			require.Equal(t, before, result, "input %s", input)
		}
		require.JSONEq(t, "[7,6]", encodedEnd(t, &before), "failed decodes must preserve the retained raw end")
	})
}

func TestActionResult_AsAccessorMatrix(t *testing.T) {
	details := []struct {
		action ActionType
		detail string
	}{
		{ActionTypeClick, `{"point":[1,2],"contact":0,"pressure":0}`},
		{ActionTypeLongPress, `{"point":[1,2],"duration":1000,"contact":0,"pressure":0}`},
		{ActionTypeSwipe, `{"begin":[1,2],"end":[[3,4]],"duration":[200]}`},
		{ActionTypeMultiSwipe, `{"swipes":[{"begin":[1,2],"end":[[3,4]],"duration":[200]}]}`},
		{ActionTypeClickKey, `{"keycode":[27],"auto_up":false}`},
		{ActionTypeKeyDown, `{"keycode":[27],"auto_up":false}`},
		{ActionTypeKeyUp, `{"keycode":[27],"auto_up":false}`},
		{ActionTypeLongPressKey, `{"keycode":[27],"duration":1000}`},
		{ActionTypeBindTarget, `{"win32":{"method":"Window","window_regex":"^Example$"},"bind_timeout":0}`},
		{ActionTypeInputText, `{"text":"hi"}`},
		{ActionTypeStartApp, `{"package":"com.example.app"}`},
		{ActionTypeStopApp, `{"package":"com.example.app"}`},
		{ActionTypeScroll, `{"point":[100,200],"dx":3,"dy":-3}`},
		{ActionTypeTouchDown, `{"contact":0,"point":[1,2],"pressure":0,"auto_up":false}`},
		{ActionTypeTouchMove, `{"contact":0,"point":[1,2],"pressure":0,"auto_up":false}`},
		{ActionTypeTouchUp, `{"contact":0,"point":[1,2],"pressure":0,"auto_up":false}`},
		{ActionTypeShell, `{"cmd":"echo hi","shell_timeout":20000,"success":true,"output":"hi"}`},
		{ActionTypeScreencap, `{"filepath":"x.png","format":"png","quality":100,"success":true}`},
	}

	results := map[ActionType]*ActionResult{}
	for _, d := range details {
		result, err := parseActionResult(string(d.action), d.detail)
		require.NoError(t, err, "action %s", d.action)
		require.NotNil(t, result)
		require.Equal(t, d.action, result.Type())
		results[d.action] = result
	}

	accessors := []struct {
		name   string
		call   func(*ActionResult) (any, bool)
		accept []ActionType
	}{
		{"AsClick", func(r *ActionResult) (any, bool) { return r.AsClick() }, []ActionType{ActionTypeClick}},
		{"AsLongPress", func(r *ActionResult) (any, bool) { return r.AsLongPress() }, []ActionType{ActionTypeLongPress}},
		{"AsSwipe", func(r *ActionResult) (any, bool) { return r.AsSwipe() }, []ActionType{ActionTypeSwipe}},
		{"AsMultiSwipe", func(r *ActionResult) (any, bool) { return r.AsMultiSwipe() }, []ActionType{ActionTypeMultiSwipe}},
		{"AsClickKey", func(r *ActionResult) (any, bool) { return r.AsClickKey() }, []ActionType{ActionTypeClickKey, ActionTypeKeyDown, ActionTypeKeyUp}},
		{"AsLongPressKey", func(r *ActionResult) (any, bool) { return r.AsLongPressKey() }, []ActionType{ActionTypeLongPressKey}},
		{"AsBindTarget", func(r *ActionResult) (any, bool) { return r.AsBindTarget() }, []ActionType{ActionTypeBindTarget}},
		{"AsInputText", func(r *ActionResult) (any, bool) { return r.AsInputText() }, []ActionType{ActionTypeInputText}},
		{"AsApp", func(r *ActionResult) (any, bool) { return r.AsApp() }, []ActionType{ActionTypeStartApp, ActionTypeStopApp}},
		{"AsScroll", func(r *ActionResult) (any, bool) { return r.AsScroll() }, []ActionType{ActionTypeScroll}},
		{"AsTouch", func(r *ActionResult) (any, bool) { return r.AsTouch() }, []ActionType{ActionTypeTouchDown, ActionTypeTouchMove, ActionTypeTouchUp}},
		{"AsShell", func(r *ActionResult) (any, bool) { return r.AsShell() }, []ActionType{ActionTypeShell}},
		{"AsScreencap", func(r *ActionResult) (any, bool) { return r.AsScreencap() }, []ActionType{ActionTypeScreencap}},
	}

	for _, acc := range accessors {
		t.Run(acc.name, func(t *testing.T) {
			for _, d := range details {
				val, ok := acc.call(results[d.action])
				if slices.Contains(acc.accept, d.action) {
					require.True(t, ok, "%s should accept %s", acc.name, d.action)
					require.NotNil(t, val)
				} else {
					require.False(t, ok, "%s should reject %s", acc.name, d.action)
					require.Nil(t, val)
				}
			}
		})
	}
}

func TestParseActionResult_EmptyAndErrorDetails(t *testing.T) {
	t.Run("empty details yield nil", func(t *testing.T) {
		for _, detail := range []string{"", "{}", "null"} {
			result, err := parseActionResult(string(ActionTypeSwipe), detail)
			require.NoError(t, err, "detail %q", detail)
			require.Nil(t, result, "detail %q", detail)
		}
	})

	t.Run("unknown action type", func(t *testing.T) {
		_, err := parseActionResult("FutureAction", `{"value":1}`)
		require.ErrorContains(t, err, "unknown action result type")
	})

	t.Run("malformed detail", func(t *testing.T) {
		_, err := parseActionResult(string(ActionTypeClick), `{"point":"bad"}`)
		require.Error(t, err, "malformed detail must be rejected")
	})
}
