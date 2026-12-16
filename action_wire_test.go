package maa

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAction_UnmarshalJSON_KnownParamErrors(t *testing.T) {
	cases := []struct {
		name string
		data string
	}{
		{"action type must be a string", `{"type":5,"param":{}}`},
		{"swipe duration must be an array", `{"type":"Swipe","param":{"duration":"bad"}}`},
		{"multi swipe starting must be a number", `{"type":"MultiSwipe","param":{"swipes":[{"starting":"bad"}]}}`},
		{"long press key duration must be a number", `{"type":"LongPressKey","param":{"duration":"bad"}}`},
		{"shell timeout must be a number", `{"type":"Shell","param":{"shell_timeout":"bad"}}`},
		{"offset must be an array", `{"type":"Click","param":{"target_offset":"bad"}}`},
		{"offset must have 2 or 4 elements", `{"type":"Click","param":{"target_offset":[1,2,3]}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			action := Action{Type: ActionTypeClick, Param: &ClickParam{Contact: 7}}
			require.Error(t, unmarshalJSON([]byte(tc.data), &action))
			require.Equal(t, ActionTypeClick, action.Type)
			param, ok := action.Param.(*ClickParam)
			require.True(t, ok, "malformed known params must not fall back to raw, got %T", action.Param)
			require.Equal(t, 7, param.Contact)
		})
	}
}

func TestActionParam_OffsetJSONOmission(t *testing.T) {
	target := NewTargetRect(Rect{100, 200, 10, 10})
	params := []struct {
		name      string
		offsetKey string
		zero      any
		nonZero   any
	}{
		{"ClickParam", "target_offset", ClickParam{Target: target}, ClickParam{Target: target, TargetOffset: Rect{1, 2, 0, 0}}},
		{"LongPressParam", "target_offset", LongPressParam{Target: target}, LongPressParam{Target: target, TargetOffset: Rect{1, 2, 0, 0}}},
		{"SwipeParam", "begin_offset", SwipeParam{Begin: target}, SwipeParam{Begin: target, BeginOffset: Rect{1, 2, 0, 0}}},
		{"MultiSwipeItem", "begin_offset", MultiSwipeItem{Begin: target}, MultiSwipeItem{Begin: target, BeginOffset: Rect{1, 2, 0, 0}}},
		{"TouchDownParam", "target_offset", TouchDownParam{Target: target}, TouchDownParam{Target: target, TargetOffset: Rect{1, 2, 0, 0}}},
		{"TouchMoveParam", "target_offset", TouchMoveParam{Target: target}, TouchMoveParam{Target: target, TargetOffset: Rect{1, 2, 0, 0}}},
		{"ScrollParam", "target_offset", ScrollParam{Target: target}, ScrollParam{Target: target, TargetOffset: Rect{1, 2, 0, 0}}},
		{"CustomActionParam", "target_offset", CustomActionParam{Target: target, CustomAction: "act"}, CustomActionParam{Target: target, TargetOffset: Rect{1, 2, 0, 0}, CustomAction: "act"}},
		{"WaitFreezesParam", "target_offset", WaitFreezesParam{Target: target}, WaitFreezesParam{Target: target, TargetOffset: Rect{1, 2, 0, 0}}},
	}
	for _, p := range params {
		t.Run(p.name, func(t *testing.T) {
			encoded, err := marshalJSON(p.zero)
			require.NoError(t, err)
			var wire map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(encoded, &wire))
			_, ok := wire[p.offsetKey]
			require.False(t, ok, "zero offset must omit %s, got %s", p.offsetKey, encoded)

			encoded, err = marshalJSON(p.nonZero)
			require.NoError(t, err)
			wire = nil
			require.NoError(t, json.Unmarshal(encoded, &wire))
			require.Contains(t, wire, p.offsetKey)
			var elements []int
			require.NoError(t, json.Unmarshal(wire[p.offsetKey], &elements))
			require.Len(t, elements, 4)
			require.Equal(t, []int{1, 2, 0, 0}, elements)
		})
	}
}

func TestAction_OffsetDecodedPointReencodesAsRect(t *testing.T) {
	var action Action
	require.NoError(t, unmarshalJSON([]byte(`{"type":"Click","param":{"target_offset":[5,10]}}`), &action))
	param, ok := action.Param.(*ClickParam)
	require.True(t, ok)
	require.Equal(t, Rect{5, 10, 1, 1}, param.TargetOffset)

	encoded, err := marshalJSON(action)
	require.NoError(t, err)
	require.JSONEq(t, `{"type":"Click","param":{"target_offset":[5,10,1,1]}}`, string(encoded))
}

func TestKeyParam_UnmarshalJSON_KeyCodeAlias(t *testing.T) {
	cases := []struct {
		name    string
		param   string
		wantKey int
	}{
		{"key still decodes", `{"key":32}`, 32},
		{"key_code alias decodes", `{"key_code":65}`, 65},
		{"key wins over key_code", `{"key":1,"key_code":2}`, 1},
		{"key wins regardless of document order", `{"key_code":2,"key":1}`, 1},
		{"neither present stays zero", `{}`, 0},
	}
	for _, actionType := range []ActionType{ActionTypeKeyDown, ActionTypeKeyUp} {
		for _, tc := range cases {
			t.Run(string(actionType)+"/"+tc.name, func(t *testing.T) {
				var action Action
				input := fmt.Sprintf(`{"type":%q,"param":%s}`, actionType, tc.param)
				require.NoError(t, unmarshalJSON([]byte(input), &action))

				key := -1
				switch p := action.Param.(type) {
				case *KeyDownParam:
					key = p.Key
				case *KeyUpParam:
					key = p.Key
				default:
					t.Fatalf("unexpected parameter type %T", action.Param)
				}
				require.Equal(t, tc.wantKey, key)

				wantParam := fmt.Sprintf(`{"key":%d}`, tc.wantKey)
				if tc.wantKey == 0 {
					wantParam = `{}`
				}
				encoded, err := marshalJSON(action)
				require.NoError(t, err)
				require.JSONEq(t, fmt.Sprintf(`{"type":%q,"param":%s}`, actionType, wantParam), string(encoded))
			})
		}
	}
}

func TestKeyParam_UnmarshalJSON_AutoUpWithAlias(t *testing.T) {
	var action Action
	require.NoError(t, unmarshalJSON([]byte(`{"type":"KeyDown","param":{"key_code":65,"auto_up":true}}`), &action))
	param, ok := action.Param.(*KeyDownParam)
	require.True(t, ok)
	require.Equal(t, 65, param.Key)
	require.NotNil(t, param.AutoUp)
	require.True(t, *param.AutoUp)
}

func TestKeyParam_UnmarshalJSON_InvalidKeys(t *testing.T) {
	for _, input := range []string{
		`{"key":"bad"}`, `{"key_code":"bad"}`, `{"key":null}`, `{"key_code":null}`, `{"key_code":[65]}`,
	} {
		keyDown := KeyDownParam{Key: 7}
		got := keyDown
		require.Error(t, unmarshalJSON([]byte(input), &got), "input %s", input)
		require.Equal(t, keyDown, got)

		keyUp := KeyUpParam{Key: 7}
		gotUp := keyUp
		require.Error(t, unmarshalJSON([]byte(input), &gotUp), "input %s", input)
		require.Equal(t, keyUp, gotUp)
	}
}

func TestCustomActionParam_UnmarshalJSON_NumberFidelity(t *testing.T) {
	t.Run("large integers are preserved exactly", func(t *testing.T) {
		const input = `{"type":"Custom","param":{"custom_action":"act","custom_action_param":{"id":9007199254740993}}}`
		var action Action
		require.NoError(t, unmarshalJSON([]byte(input), &action))
		param, ok := action.Param.(*CustomActionParam)
		require.True(t, ok)
		require.Equal(t, "act", param.CustomAction)
		obj, ok := param.CustomActionParam.(map[string]any)
		require.True(t, ok)
		require.Equal(t, json.Number("9007199254740993"), obj["id"])

		encoded, err := marshalJSON(action)
		require.NoError(t, err)
		require.Equal(t, input, string(encoded))
	})

	t.Run("nested arrays strings and floats are unaffected", func(t *testing.T) {
		const input = `{"type":"Custom","param":{"custom_action_param":{"big":[9007199254740994,-9007199254740995],"flag":true,"nested":{"n":9007199254740996},"ratio":1.5,"text":"hi"}}}`
		var action Action
		require.NoError(t, unmarshalJSON([]byte(input), &action))

		encoded, err := marshalJSON(action)
		require.NoError(t, err)
		require.Equal(t, input, string(encoded))
	})

	t.Run("scalar param value", func(t *testing.T) {
		const input = `{"type":"Custom","param":{"custom_action_param":42}}`
		var action Action
		require.NoError(t, unmarshalJSON([]byte(input), &action))
		param, ok := action.Param.(*CustomActionParam)
		require.True(t, ok)
		require.Equal(t, json.Number("42"), param.CustomActionParam)

		encoded, err := marshalJSON(action)
		require.NoError(t, err)
		require.Equal(t, input, string(encoded))
	})

	t.Run("destination is preserved on error", func(t *testing.T) {
		original := CustomActionParam{CustomAction: "act", CustomActionParam: map[string]any{"x": 1}}
		got := original
		require.Error(t, unmarshalJSON([]byte(`{"custom_action":"new","target_offset":[1,2,3]}`), &got))
		require.Equal(t, original, got)
	})
}

func TestLongPressDuration_MarshalPointer(t *testing.T) {
	cases := []struct {
		name       string
		action     *Action
		wantOutput string
	}{
		{"LongPress nil duration omits the key", ActLongPress(LongPressParam{}), `{"type":"LongPress","param":{}}`},
		{"LongPress explicit zero emits zero", ActLongPress(LongPressParam{Duration: durationPointer(0)}), `{"type":"LongPress","param":{"duration":0}}`},
		{"LongPress value in milliseconds", ActLongPress(LongPressParam{Duration: durationPointer(500 * time.Millisecond)}), `{"type":"LongPress","param":{"duration":500}}`},
		{"LongPressKey nil duration omits the key", ActLongPressKey(LongPressKeyParam{Key: []int{24}}), `{"type":"LongPressKey","param":{"key":[24]}}`},
		{"LongPressKey explicit zero emits zero", ActLongPressKey(LongPressKeyParam{Duration: durationPointer(0)}), `{"type":"LongPressKey","param":{"duration":0}}`},
		{"LongPressKey value in milliseconds", ActLongPressKey(LongPressKeyParam{Key: []int{24}, Duration: durationPointer(500 * time.Millisecond)}), `{"type":"LongPressKey","param":{"key":[24],"duration":500}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			encoded, err := marshalJSON(tc.action)
			require.NoError(t, err)
			require.JSONEq(t, tc.wantOutput, string(encoded))
		})
	}
}

func TestLongPressDuration_UnmarshalPointer(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		wantNil bool
		wantMs  int64
	}{
		{"LongPress absent duration stays nil", `{"type":"LongPress","param":{}}`, true, 0},
		{"LongPress explicit zero round-trips", `{"type":"LongPress","param":{"duration":0}}`, false, 0},
		{"LongPress value decodes", `{"type":"LongPress","param":{"duration":500}}`, false, 500},
		{"LongPressKey absent duration stays nil", `{"type":"LongPressKey","param":{"key":[24]}}`, true, 0},
		{"LongPressKey explicit zero round-trips", `{"type":"LongPressKey","param":{"duration":0}}`, false, 0},
		{"LongPressKey value decodes", `{"type":"LongPressKey","param":{"key":[24],"duration":800}}`, false, 800},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var action Action
			require.NoError(t, unmarshalJSON([]byte(tc.input), &action))
			var duration *time.Duration
			switch p := action.Param.(type) {
			case *LongPressParam:
				duration = p.Duration
			case *LongPressKeyParam:
				duration = p.Duration
			default:
				t.Fatalf("unexpected parameter type %T", action.Param)
			}
			if tc.wantNil {
				require.Nil(t, duration)
			} else {
				require.NotNil(t, duration)
				require.Equal(t, tc.wantMs, duration.Milliseconds())
			}

			encoded, err := marshalJSON(action)
			require.NoError(t, err)
			require.JSONEq(t, tc.input, string(encoded))
		})
	}
}

func TestLongPressDuration_UnmarshalOverflow(t *testing.T) {
	for _, input := range []string{
		`{"duration":9223372036854775807}`,
		`{"duration":-9223372036854775808}`,
	} {
		longPress := LongPressParam{Contact: 3}
		got := longPress
		require.ErrorContains(t, unmarshalJSON([]byte(input), &got), "time.Duration range")
		require.Equal(t, longPress, got)

		longPressKey := LongPressKeyParam{Key: []int{24}}
		gotKey := longPressKey
		require.ErrorContains(t, unmarshalJSON([]byte(input), &gotKey), "time.Duration range")
		require.Equal(t, longPressKey, gotKey)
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

func TestShellParam_UnmarshalJSON_Overflow(t *testing.T) {
	for _, input := range []string{
		`{"cmd":"new","shell_timeout":9223372036854775807}`,
		`{"cmd":"new","shell_timeout":-9223372036854775808}`,
	} {
		timeout := time.Second
		original := ShellParam{Cmd: "old", ShellTimeout: &timeout}
		got := original
		require.ErrorContains(t, unmarshalJSON([]byte(input), &got), "time.Duration range")
		require.Equal(t, original, got)
	}
}

func TestAction_AutoUpJSON(t *testing.T) {
	for _, actionType := range []ActionType{ActionTypeTouchDown, ActionTypeKeyDown} {
		for _, value := range []string{"", "true", "false"} {
			name := value
			if name == "" {
				name = "unspecified"
			}
			t.Run(string(actionType)+"/"+name, func(t *testing.T) {
				param := `{"key":65}`
				if actionType == ActionTypeTouchDown {
					param = `{"contact":1,"target_offset":[3,4,1,1]}`
				}
				if value != "" {
					param = param[:len(param)-1] + `,"auto_up":` + value + `}`
				}
				input := fmt.Sprintf(`{"type":%q,"param":%s}`, actionType, param)
				var action Action
				require.NoError(t, unmarshalJSON([]byte(input), &action))
				var autoUp *bool
				switch p := action.Param.(type) {
				case *TouchDownParam:
					autoUp = p.AutoUp
				case *KeyDownParam:
					autoUp = p.AutoUp
				default:
					t.Fatalf("unexpected parameter type %T", action.Param)
				}
				if value == "" {
					require.Nil(t, autoUp)
				} else {
					require.NotNil(t, autoUp)
					require.Equal(t, value == "true", *autoUp)
				}
				output, err := marshalJSON(action)
				require.NoError(t, err)
				require.JSONEq(t, input, string(output))
			})
		}
	}
}

func TestResource_OverridePipeline_AutoUp(t *testing.T) {
	for _, actionType := range []ActionType{ActionTypeTouchDown, ActionTypeKeyDown} {
		t.Run(string(actionType), func(t *testing.T) {
			res := createResource(t)
			t.Cleanup(func() { require.NoError(t, res.Destroy()) })
			makeAction := func(autoUp *bool) *Action {
				if actionType == ActionTypeTouchDown {
					return ActTouchDown(TouchDownParam{Contact: 1, AutoUp: autoUp})
				}
				return &Action{Type: ActionTypeKeyDown, Param: &KeyDownParam{Key: 65, AutoUp: autoUp}}
			}
			enabled, disabled := true, false
			for _, step := range []struct {
				name  string
				value *bool
				want  bool
			}{
				{"enable", &enabled, true},
				{"inherit enabled", nil, true},
				{"disable", &disabled, false},
				{"inherit disabled", nil, false},
			} {
				require.NoError(t, res.OverridePipeline(map[string]*Node{
					"AutoUp": {Action: makeAction(step.value)},
				}), step.name)
				node, err := res.GetNode("AutoUp")
				require.NoError(t, err, step.name)
				require.NotNil(t, node.Action)
				var autoUp *bool
				switch p := node.Action.Param.(type) {
				case *TouchDownParam:
					autoUp = p.AutoUp
				case *KeyDownParam:
					autoUp = p.AutoUp
				default:
					t.Fatalf("unexpected parameter type %T", node.Action.Param)
				}
				require.NotNil(t, autoUp, step.name)
				require.Equal(t, step.want, *autoUp, step.name)
			}
		})
	}
}
