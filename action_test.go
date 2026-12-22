package maa

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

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

func TestKeyParam_UnmarshalJSON_KeyCodeAlias(t *testing.T) {
	cases := []struct {
		name    string
		param   string
		wantKey int
	}{
		{"key_code alias decodes", `{"key_code":65}`, 65},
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

func TestKeyParam_UnmarshalJSON_InvalidKeys(t *testing.T) {
	for _, input := range []string{
		`{"key":null}`, `{"key_code":null}`, `{"key_code":[65]}`,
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
}

func TestLongPressDuration_PointerJSON(t *testing.T) {
	cases := []struct {
		name        string
		input       string
		constructed *Action
		wantNil     bool
		wantMs      int64
	}{
		{"LongPress nil duration omits the key", `{"type":"LongPress","param":{}}`, ActLongPress(LongPressParam{}), true, 0},
		{"LongPress explicit zero emits zero", `{"type":"LongPress","param":{"duration":0}}`, ActLongPress(LongPressParam{Duration: durationPointer(0)}), false, 0},
		{"LongPress value in milliseconds", `{"type":"LongPress","param":{"duration":500}}`, ActLongPress(LongPressParam{Duration: durationPointer(500 * time.Millisecond)}), false, 500},
		{"LongPressKey nil duration omits the key", `{"type":"LongPressKey","param":{"key":[24]}}`, ActLongPressKey(LongPressKeyParam{Key: []int{24}}), true, 0},
		{"LongPressKey explicit zero emits zero", `{"type":"LongPressKey","param":{"duration":0}}`, ActLongPressKey(LongPressKeyParam{Duration: durationPointer(0)}), false, 0},
		{"LongPressKey value in milliseconds", `{"type":"LongPressKey","param":{"key":[24],"duration":800}}`, ActLongPressKey(LongPressKeyParam{Key: []int{24}, Duration: durationPointer(800 * time.Millisecond)}), false, 800},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			encoded, err := marshalJSON(tc.constructed)
			require.NoError(t, err)
			require.JSONEq(t, tc.input, string(encoded))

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

			encoded, err = marshalJSON(action)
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
			runTrinaryInheritance(t, []trinaryStep[bool]{
				{"enable", &enabled, true},
				{"inherit enabled", nil, true},
				{"disable", &disabled, false},
				{"inherit disabled", nil, false},
			}, func(autoUp *bool) {
				require.NoError(t, res.OverridePipeline(map[string]*Node{
					"AutoUp": {Action: makeAction(autoUp)},
				}))
			}, func(t *testing.T) bool {
				node, err := res.GetNode("AutoUp")
				require.NoError(t, err)
				require.NotNil(t, node.Action)
				switch p := node.Action.Param.(type) {
				case *TouchDownParam:
					require.NotNil(t, p.AutoUp)
					return *p.AutoUp
				case *KeyDownParam:
					require.NotNil(t, p.AutoUp)
					return *p.AutoUp
				default:
					t.Fatalf("unexpected parameter type %T", node.Action.Param)
					return false
				}
			})
		})
	}
}
