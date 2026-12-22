package maa

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNode_V1FlatDecode(t *testing.T) {
	input := `{
		"V1": {
			"recognition": "ColorMatch",
			"lower": [1, 2, 3],
			"upper": [[9, 9, 9]],
			"action": "Swipe",
			"begin": [100, 100],
			"end": [200, 200],
			"duration": 500,
			"next": ["V1b"],
			"on_error": "[JumpBack]V1b"
		},
		"V1b": {"action": "ClickKey", "key": 27}
	}`

	var nodes map[string]*Node
	require.NoError(t, json.Unmarshal([]byte(input), &nodes))

	color, ok := nodes["V1"].Recognition.Param.(*ColorMatchParam)
	require.True(t, ok, "v1 flat recognition should decode typed, got %T", nodes["V1"].Recognition.Param)
	require.Equal(t, RecognitionTypeColorMatch, nodes["V1"].Recognition.Type)
	require.Equal(t, [][]int{{1, 2, 3}}, color.Lower, "flat single row normalizes to one row")
	require.Equal(t, [][]int{{9, 9, 9}}, color.Upper)

	swipe, ok := nodes["V1"].Action.Param.(*SwipeParam)
	require.True(t, ok, "v1 flat action should decode typed, got %T", nodes["V1"].Action.Param)
	require.Equal(t, ActionTypeSwipe, nodes["V1"].Action.Type)
	require.Equal(t, []time.Duration{500 * time.Millisecond}, swipe.Duration)
	require.Len(t, swipe.End, 1, "flat end target normalizes to a one-element list")
	require.Equal(t, []NextItem{{Name: "V1b"}}, nodes["V1"].Next)
	require.Equal(t, []NextItem{{Name: "V1b", JumpBack: true}}, nodes["V1"].OnError)

	click, ok := nodes["V1b"].Action.Param.(*ClickKeyParam)
	require.True(t, ok)
	require.Equal(t, []int{27}, click.Key, "scalar key normalizes to a one-element array")

	encoded, err := json.Marshal(nodes)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"V1": {
			"recognition": {"type": "ColorMatch", "param": {"lower": [[1,2,3]], "upper": [[9,9,9]]}},
			"action": {"type": "Swipe", "param": {"begin": [100,100,1,1], "end": [[200,200,1,1]], "duration": [500]}},
			"next": [{"name": "V1b", "jump_back": false, "anchor": false}],
			"on_error": [{"name": "V1b", "jump_back": true, "anchor": false}]
		},
		"V1b": {"action": {"type": "ClickKey", "param": {"key": [27]}}}
	}`, string(encoded), "re-encoding emits canonical v2")

	var bare Node
	require.NoError(t, json.Unmarshal([]byte(`{"recognition": "TemplateMatch", "action": "Click"}`), &bare))
	require.Equal(t, RecognitionTypeTemplateMatch, bare.Recognition.Type)
	require.Equal(t, &TemplateMatchParam{}, bare.Recognition.Param)
	require.Equal(t, ActionTypeClick, bare.Action.Type)
	require.Equal(t, &ClickParam{}, bare.Action.Param)
}

func TestNode_FailureInvariance(t *testing.T) {
	rateLimit := int64(100)
	for name, payload := range map[string]string{
		"bad v1 flat field": `{"recognition": "ColorMatch", "lower": "x"}`,
		"bad next entry":    `{"next": ["A", null]}`,
	} {
		t.Run(name, func(t *testing.T) {
			seeded := Node{
				Name:        "keep",
				Recognition: RecColorMatch(ColorMatchParam{Count: 3}),
				Next:        []NextItem{{Name: "keep"}},
				RateLimit:   &rateLimit,
			}
			before := seeded
			require.Error(t, json.Unmarshal([]byte(payload), &seeded))
			require.Equal(t, before, seeded)
		})
	}
}

func TestAction_AbsentParamFlatFields(t *testing.T) {
	t.Run("flat fields decode into the typed param", func(t *testing.T) {
		var action Action
		require.NoError(t, json.Unmarshal([]byte(`{"type":"Click","contact":1}`), &action))
		click, ok := action.Param.(*ClickParam)
		require.True(t, ok, "flat fields should decode typed, got %T", action.Param)
		require.Equal(t, 1, click.Contact)
	})

	t.Run("flat fields survive a re-encode in nested form", func(t *testing.T) {
		var action Action
		require.NoError(t, json.Unmarshal([]byte(`{"type":"Click","contact":1}`), &action))
		encoded, err := json.Marshal(&action)
		require.NoError(t, err)
		require.JSONEq(t, `{"type":"Click","param":{"contact":1}}`, string(encoded))
	})

	t.Run("failure invariance on a bad flat field", func(t *testing.T) {
		action := Action{Type: ActionTypeClick, Param: &ClickParam{Contact: 3}}
		before := Action{Type: action.Type, Param: action.Param}
		require.Error(t, json.Unmarshal([]byte(`{"type":"Click","contact":"x"}`), &action))
		require.Equal(t, before, action)
	})
}

func TestSwipeShorthandNormalization(t *testing.T) {
	decode := func(t *testing.T, param string) *SwipeParam {
		t.Helper()
		var action Action
		require.NoError(t, json.Unmarshal([]byte(`{"type":"Swipe","param":`+param+`}`), &action))
		swipe, ok := action.Param.(*SwipeParam)
		require.True(t, ok)
		return swipe
	}

	t.Run("end single forms normalize to one-element lists", func(t *testing.T) {
		for name, value := range map[string]string{
			"point":     `[100, 100]`,
			"rectangle": `[100, 100, 10, 10]`,
			"node name": `"NodeA"`,
			"true":      `true`,
		} {
			t.Run(name, func(t *testing.T) {
				swipe := decode(t, `{"end": `+value+`}`)
				require.Len(t, swipe.End, 1)
			})
		}
	})

	t.Run("end list form and empty list unchanged", func(t *testing.T) {
		swipe := decode(t, `{"end": [[100, 100, 10, 10], [200, 200, 10, 10]]}`)
		require.Len(t, swipe.End, 2)
		swipe = decode(t, `{"end": []}`)
		require.Empty(t, swipe.End)
		swipe = decode(t, `{"end_offset": []}`)
		require.Empty(t, swipe.EndOffset)
	})

	t.Run("scalar-headed end lists stay lists", func(t *testing.T) {
		swipe := decode(t, `{"end": ["NodeA", "NodeB"]}`)
		require.Len(t, swipe.End, 2)
		swipe = decode(t, `{"end": [true, true]}`)
		require.Len(t, swipe.End, 2)
		swipe = decode(t, `{"end": [true, [1, 2, 3, 4]]}`)
		require.Len(t, swipe.End, 2)
	})

	t.Run("end_offset single flat rectangle normalizes", func(t *testing.T) {
		swipe := decode(t, `{"end_offset": [0, 0, 5, 5]}`)
		require.Equal(t, []Rect{{0, 0, 5, 5}}, swipe.EndOffset)
	})

	t.Run("scalar timing normalizes", func(t *testing.T) {
		swipe := decode(t, `{"duration": 500, "end_hold": 100}`)
		require.Equal(t, []time.Duration{500 * time.Millisecond}, swipe.Duration)
		require.Equal(t, []time.Duration{100 * time.Millisecond}, swipe.EndHold)
	})

	t.Run("null timing stays nil", func(t *testing.T) {
		swipe := decode(t, `{"duration": null, "end_hold": null}`)
		require.Nil(t, swipe.Duration)
		require.Nil(t, swipe.EndHold)
	})

	t.Run("multi-swipe items normalize the same way", func(t *testing.T) {
		var action Action
		require.NoError(t, json.Unmarshal([]byte(`{"type":"MultiSwipe","param":{"swipes":[
			{"end": [100, 100, 10, 10], "duration": 300, "end_offset": [1, 2, 3, 4], "end_hold": 50}]}}`), &action))
		multi, ok := action.Param.(*MultiSwipeParam)
		require.True(t, ok)
		require.Len(t, multi.Swipes, 1)
		item := multi.Swipes[0]
		require.Len(t, item.End, 1)
		require.Equal(t, []time.Duration{300 * time.Millisecond}, item.Duration)
		require.Equal(t, []time.Duration{50 * time.Millisecond}, item.EndHold)
		require.Equal(t, []Rect{{1, 2, 3, 4}}, item.EndOffset)
	})
}

func TestKeyShorthandNormalization(t *testing.T) {
	t.Run("long press key scalar", func(t *testing.T) {
		var action Action
		require.NoError(t, json.Unmarshal([]byte(`{"type":"LongPressKey","param":{"key":27}}`), &action))
		require.Equal(t, []int{27}, action.Param.(*LongPressKeyParam).Key)
	})

	t.Run("null key stays nil", func(t *testing.T) {
		var action Action
		require.NoError(t, json.Unmarshal([]byte(`{"type":"ClickKey","param":{"key":null}}`), &action))
		require.Nil(t, action.Param.(*ClickKeyParam).Key)
	})
}

func TestColorMatchFlatRows(t *testing.T) {
	t.Run("nested rows unchanged", func(t *testing.T) {
		var recognition Recognition
		require.NoError(t, json.Unmarshal([]byte(`{"type":"ColorMatch","param":{"lower":[[1,2,3],[4,5,6]]}}`), &recognition))
		color, ok := recognition.Param.(*ColorMatchParam)
		require.True(t, ok)
		require.Equal(t, [][]int{{1, 2, 3}, {4, 5, 6}}, color.Lower)
	})

	t.Run("mixed and malformed rows rejected with invariance", func(t *testing.T) {
		recognition := Recognition{Type: RecognitionTypeColorMatch, Param: &ColorMatchParam{Count: 2}}
		before := recognition
		for _, payload := range []string{
			`{"type":"ColorMatch","param":{"lower":[[1,2],3]}}`,
			`{"type":"ColorMatch","param":{"lower":[[1,2],"x"]}}`,
			`{"type":"ColorMatch","param":{"lower":"x"}}`,
		} {
			require.Error(t, json.Unmarshal([]byte(payload), &recognition), payload)
			require.Equal(t, before, recognition, payload)
		}
	})
}

func TestWaitFreezesNullRejectedAtNodeLevel(t *testing.T) {
	rateLimit := int64(100)
	for _, key := range [...]string{"pre_wait_freezes", "post_wait_freezes", "repeat_wait_freezes"} {
		seeded := Node{
			RateLimit:         &rateLimit,
			PreWaitFreezes:    &WaitFreezesParam{Time: time.Second},
			PostWaitFreezes:   &WaitFreezesParam{Time: 2 * time.Second},
			RepeatWaitFreezes: &WaitFreezesParam{Time: 3 * time.Second},
		}
		before := seeded
		require.Error(t, json.Unmarshal([]byte(`{"`+key+`":null}`), &seeded), key)
		require.Equal(t, before, seeded, key)
	}

	var node Node
	require.NoError(t, json.Unmarshal([]byte(`{"action":"DoNothing"}`), &node))
	require.Nil(t, node.PreWaitFreezes, "absent fields stay nil and inherit")
}

func TestWaitFreezesParam_MarshalJSON(t *testing.T) {
	param := WaitFreezesParam{
		Time:         1500 * time.Millisecond,
		Target:       NewTargetBool(true),
		TargetOffset: Rect{1, 2, 3, 4},
		Threshold:    0.9,
		Method:       3,
		RateLimit:    500 * time.Millisecond,
		Timeout:      20 * time.Second,
	}
	data, err := json.Marshal(param)
	require.NoError(t, err)
	require.JSONEq(t,
		`{"time":1500,"target":true,"target_offset":[1,2,3,4],"threshold":0.9,"method":3,"rate_limit":500,"timeout":20000}`,
		string(data))
}

func TestWaitFreezesParam_ZeroMarshalsEmpty(t *testing.T) {
	data, err := json.Marshal(WaitFreezesParam{})
	require.NoError(t, err)
	require.JSONEq(t, `{}`, string(data))
}

func TestWaitFreezesParam_UnmarshalJSON(t *testing.T) {
	var param WaitFreezesParam
	require.NoError(t, unmarshalJSON([]byte(
		`{"time":1500,"target":true,"target_offset":[1,2,3,4],"threshold":0.9,"method":3,"rate_limit":500,"timeout":20000}`),
		&param))
	require.Equal(t, 1500*time.Millisecond, param.Time)
	require.Equal(t, NewTargetBool(true), param.Target)
	require.Equal(t, Rect{1, 2, 3, 4}, param.TargetOffset)
	require.Equal(t, 0.9, param.Threshold)
	require.Equal(t, 3, param.Method)
	require.Equal(t, 500*time.Millisecond, param.RateLimit)
	require.Equal(t, 20*time.Second, param.Timeout)
}

func TestWaitFreezesParam_UnmarshalJSON_FailurePreservesParam(t *testing.T) {
	seed := func() WaitFreezesParam {
		return WaitFreezesParam{
			Time:         time.Second,
			Target:       NewTargetString("NodeA"),
			TargetOffset: Rect{1, 2, 3, 4},
			Threshold:    0.9,
			Method:       3,
			RateLimit:    500 * time.Millisecond,
			Timeout:      20 * time.Second,
		}
	}
	for _, tc := range []struct {
		name    string
		payload string
	}{
		{"bad target offset", `{"target_offset":[1,2,3]}`},
		{"non-numeric scalar", `"fast"`},
		{"explicit null", `null`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seeded := seed()
			require.Error(t, json.Unmarshal([]byte(tc.payload), &seeded))
			require.Equal(t, seed(), seeded)
		})
	}
}

func TestWaitFreezesParam_NumericShorthand(t *testing.T) {
	var param WaitFreezesParam
	require.NoError(t, json.Unmarshal([]byte(`500`), &param))
	require.Equal(t, WaitFreezesParam{Time: 500 * time.Millisecond}, param)
	encoded, err := json.Marshal(&param)
	require.NoError(t, err)
	require.JSONEq(t, `{"time":500}`, string(encoded))
}

func TestWaitFreezesParam_NumericShorthandDurationBounds(t *testing.T) {
	const maxMilliseconds = math.MaxInt64 / int64(time.Millisecond)
	for _, ms := range []int64{maxMilliseconds, -maxMilliseconds} {
		t.Run("valid_"+strconv.FormatInt(ms, 10), func(t *testing.T) {
			var param WaitFreezesParam
			require.NoError(t, json.Unmarshal([]byte(strconv.FormatInt(ms, 10)), &param))
			require.Equal(t, ms, param.Time.Milliseconds())
		})
	}
	for _, ms := range []int64{maxMilliseconds + 1, -maxMilliseconds - 1} {
		t.Run("overflow_"+strconv.FormatInt(ms, 10), func(t *testing.T) {
			seeded := WaitFreezesParam{
				Time:         time.Second,
				Target:       NewTargetString("Keep"),
				TargetOffset: Rect{1, 2, 3, 4},
				Threshold:    0.9,
				Method:       3,
				RateLimit:    500 * time.Millisecond,
				Timeout:      20 * time.Second,
			}
			before := seeded
			require.ErrorContains(t, json.Unmarshal([]byte(strconv.FormatInt(ms, 10)), &seeded), "time.Duration range")
			require.Equal(t, before, seeded)
		})
	}
}

func TestCommandArgsShorthand(t *testing.T) {
	t.Run("array form unchanged and null stays nil", func(t *testing.T) {
		var action Action
		require.NoError(t, json.Unmarshal([]byte(`{"type":"Command","param":{"args":["-c","ls"]}}`), &action))
		require.Equal(t, []string{"-c", "ls"}, action.Param.(*CommandParam).Args)
		require.NoError(t, json.Unmarshal([]byte(`{"type":"Command","param":{"exec":"sh","args":null,"detach":true}}`), &action))
		cmd := action.Param.(*CommandParam)
		require.Nil(t, cmd.Args)
		require.True(t, cmd.Detach, "fields alongside a null args still decode")
	})

	t.Run("failure invariance on a bad args entry", func(t *testing.T) {
		action := Action{Type: ActionTypeCommand, Param: &CommandParam{Exec: "sh", Args: []string{"keep"}}}
		before := Action{Type: action.Type, Param: action.Param}
		require.Error(t, json.Unmarshal([]byte(`{"type":"Command","param":{"args":[1]}}`), &action))
		require.Equal(t, before, action)
	})
}

func TestInlineSubRecognitionForms(t *testing.T) {
	for name, input := range map[string]string{
		"v1 string recognition":          `{"sub_name":"s","recognition":"ColorMatch","lower":[[1,2,3]]}`,
		"nested recognition flat fields": `{"sub_name":"s","recognition":{"type":"ColorMatch","lower":[[1,2,3]]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			var item SubRecognitionItem
			require.NoError(t, json.Unmarshal([]byte(input), &item))
			require.NotNil(t, item.Inline)
			require.Equal(t, "s", item.Inline.SubName)
			require.Equal(t, RecognitionTypeColorMatch, item.Inline.Recognition.Type)
			color, ok := item.Inline.Recognition.Param.(*ColorMatchParam)
			require.True(t, ok, "inline recognition flat fields should decode typed, got %T", item.Inline.Recognition.Param)
			require.Equal(t, [][]int{{1, 2, 3}}, color.Lower)
		})
	}
}

func TestRecognition_AbsentParamFallsBackToObject(t *testing.T) {
	t.Run("flat fields decode and re-encode in nested form", func(t *testing.T) {
		var recognition Recognition
		require.NoError(t, json.Unmarshal([]byte(`{"type":"ColorMatch","lower":[[1,2,3]],"upper":[[9,9,9]]}`), &recognition))
		param, ok := recognition.Param.(*ColorMatchParam)
		require.True(t, ok, "flat fields should decode into the typed param, got %T", recognition.Param)
		require.Equal(t, [][]int{{1, 2, 3}}, param.Lower)
		require.Equal(t, [][]int{{9, 9, 9}}, param.Upper)
		encoded, err := json.Marshal(&recognition)
		require.NoError(t, err)
		require.JSONEq(t, `{"type":"ColorMatch","param":{"lower":[[1,2,3]],"upper":[[9,9,9]]}}`, string(encoded))
	})

	t.Run("explicit param wins over flat fields", func(t *testing.T) {
		var recognition Recognition
		require.NoError(t, json.Unmarshal([]byte(`{"type":"ColorMatch","lower":[[9,9,9]],"param":{"count":5}}`), &recognition))
		param, ok := recognition.Param.(*ColorMatchParam)
		require.True(t, ok)
		require.Equal(t, 5, param.Count)
		require.Nil(t, param.Lower, "flat fields must be ignored when param is present, matching the native parser")
	})
}

func TestNode_NextOnErrorShorthand(t *testing.T) {
	t.Run("single string becomes a one-item list", func(t *testing.T) {
		var node Node
		require.NoError(t, json.Unmarshal([]byte(`{"next":"A"}`), &node))
		require.Equal(t, []NextItem{{Name: "A"}}, node.Next)
	})

	t.Run("single object becomes a one-item list", func(t *testing.T) {
		var node Node
		require.NoError(t, json.Unmarshal([]byte(`{"on_error":{"name":"A","anchor":true}}`), &node))
		require.Equal(t, []NextItem{{Name: "A", Anchor: true}}, node.OnError)
	})

	t.Run("mixed array of strings and objects", func(t *testing.T) {
		var node Node
		require.NoError(t, json.Unmarshal([]byte(`{"next":["A",{"name":"B","jump_back":true}]}`), &node))
		require.Equal(t, []NextItem{{Name: "A"}, {Name: "B", JumpBack: true}}, node.Next)
	})

	t.Run("attribute prefixes set the corresponding flags", func(t *testing.T) {
		var node Node
		require.NoError(t, json.Unmarshal([]byte(`{"next":"[JumpBack][Anchor]X"}`), &node))
		require.Equal(t, []NextItem{{Name: "X", JumpBack: true, Anchor: true}}, node.Next)
	})

	t.Run("unrecognized prefix is ignored", func(t *testing.T) {
		var node Node
		require.NoError(t, json.Unmarshal([]byte(`{"next":"[Typo]Y"}`), &node))
		require.Equal(t, []NextItem{{Name: "Y"}}, node.Next)
	})

	t.Run("shorthand re-encodes in object form", func(t *testing.T) {
		var node Node
		require.NoError(t, json.Unmarshal([]byte(`{"next":"[JumpBack]A"}`), &node))
		encoded, err := json.Marshal(&node)
		require.NoError(t, err)
		require.JSONEq(t, `{"next":[{"name":"A","jump_back":true,"anchor":false}]}`, string(encoded))
	})

	t.Run("null and empty values stay nil-length", func(t *testing.T) {
		var node Node
		require.NoError(t, json.Unmarshal([]byte(`{"next":null,"on_error":[]}`), &node))
		require.Empty(t, node.Next)
		require.Empty(t, node.OnError)
	})

	t.Run("rejects invalid entries", func(t *testing.T) {
		for name, input := range map[string]string{
			"unclosed prefix":     `{"next":"[JumpBack"}`,
			"empty name":          `{"next":"[JumpBack]"}`,
			"null array entry":    `{"next":["A",null]}`,
			"number array entry":  `{"next":[1]}`,
			"single number":       `{"next":5}`,
			"unclosed on_error":   `{"on_error":"[Anchor"}`,
			"boolean array entry": `{"on_error":[true]}`,
		} {
			t.Run(name, func(t *testing.T) {
				var node Node
				require.Error(t, json.Unmarshal([]byte(input), &node), "%s should be rejected", input)
			})
		}
	})
}

func TestPipelineV2UnknownActionParamRoundTrip(t *testing.T) {
	cases := []struct {
		name  string
		param string
	}{
		{
			name:  "object with large integer",
			param: `{"value":9007199254740993,"nested":{"enabled":true}}`,
		},
		{
			name:  "array",
			param: `[1,"two",{"three":3}]`,
		},
		{
			name:  "string",
			param: `"opaque parameter"`,
		},
		{
			name:  "null",
			param: `null`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := []byte(fmt.Sprintf(`{"type":"FutureAction","param":%s}`, tc.param))
			var action Action
			require.NoError(t, unmarshalJSON(input, &action), "decode unknown action")
			require.Equal(t, ActionType("FutureAction"), action.Type)
			raw, ok := action.Param.(*RawActionParam)
			require.True(t, ok, "unknown action parameter should use RawActionParam, got %T", action.Param)
			require.Equal(t, tc.param, string(*raw), "raw JSON should preserve the parameter data")

			encoded, err := marshalJSON(&action)
			require.NoError(t, err)
			require.JSONEq(t, string(input), string(encoded), "unknown action parameter should not be double encoded")

			standardEncoded, err := json.Marshal(&action)
			require.NoError(t, err)
			require.JSONEq(t, string(input), string(standardEncoded), "standard encoding/json must preserve pipeline v2 shape")
		})
	}
}

func TestPipelineV2UnknownRecognitionParamRoundTrip(t *testing.T) {
	cases := []struct {
		name  string
		param string
	}{
		{
			name:  "object with large integer",
			param: `{"value":9007199254740993,"escaped":"\\u2028"}`,
		},
		{
			name:  "array",
			param: `[false,null,{"value":-7}]`,
		},
		{
			name:  "string",
			param: `"opaque recognition parameter"`,
		},
		{
			name:  "null",
			param: `null`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := []byte(fmt.Sprintf(`{"type":"FutureRecognition","param":%s}`, tc.param))
			var recognition Recognition
			require.NoError(t, unmarshalJSON(input, &recognition), "decode unknown recognition")
			require.Equal(t, RecognitionType("FutureRecognition"), recognition.Type)
			raw, ok := recognition.Param.(*RawRecognitionParam)
			require.True(t, ok, "unknown recognition parameter should use RawRecognitionParam, got %T", recognition.Param)
			require.Equal(t, tc.param, string(*raw), "raw JSON should preserve the parameter data")

			encoded, err := marshalJSON(&recognition)
			require.NoError(t, err)
			require.JSONEq(t, string(input), string(encoded), "unknown recognition parameter should not be double encoded")

			standardEncoded, err := json.Marshal(&recognition)
			require.NoError(t, err)
			require.JSONEq(t, string(input), string(standardEncoded), "standard encoding/json must preserve pipeline v2 shape")
		})
	}
}

func TestPipelineV2UnknownParamMissingFallsBackToWholeObject(t *testing.T) {
	t.Run("action", func(t *testing.T) {
		var action Action
		require.NoError(t, unmarshalJSON([]byte(`{"type":"FutureAction"}`), &action))
		require.Equal(t, ActionType("FutureAction"), action.Type)
		raw, ok := action.Param.(*RawActionParam)
		require.True(t, ok, "missing param should decode the whole object for unknown types, got %T", action.Param)
		require.JSONEq(t, `{"type":"FutureAction"}`, string(*raw))
	})

	t.Run("recognition", func(t *testing.T) {
		var recognition Recognition
		require.NoError(t, unmarshalJSON([]byte(`{"type":"FutureRecognition"}`), &recognition))
		require.Equal(t, RecognitionType("FutureRecognition"), recognition.Type)
		raw, ok := recognition.Param.(*RawRecognitionParam)
		require.True(t, ok, "missing param should decode the whole object for unknown types, got %T", recognition.Param)
		require.JSONEq(t, `{"type":"FutureRecognition"}`, string(*raw))
	})
}

func TestPipelineV2UnknownParamDecodeErrorsAndDestinationReuse(t *testing.T) {
	t.Run("missing known action parameter resets to a zero parameter", func(t *testing.T) {
		action := Action{Type: ActionTypeClick, Param: &ClickParam{Contact: 7}}
		require.NoError(t, unmarshalJSON([]byte(`{"type":"Click"}`), &action))
		require.Equal(t, ActionTypeClick, action.Type)
		require.Equal(t, &ClickParam{}, action.Param)
	})

	t.Run("null known action parameter clears an existing parameter", func(t *testing.T) {
		action := Action{Type: ActionTypeClick, Param: &ClickParam{Contact: 7}}
		require.NoError(t, unmarshalJSON([]byte(`{"type":"Click","param":null}`), &action))
		require.Equal(t, ActionTypeClick, action.Type)
		require.Nil(t, action.Param)
	})

	t.Run("missing known recognition parameter resets to a zero parameter", func(t *testing.T) {
		recognition := Recognition{Type: RecognitionTypeTemplateMatch, Param: &TemplateMatchParam{Template: []string{"old.png"}}}
		require.NoError(t, unmarshalJSON([]byte(`{"type":"TemplateMatch"}`), &recognition))
		require.Equal(t, RecognitionTypeTemplateMatch, recognition.Type)
		require.Equal(t, &TemplateMatchParam{}, recognition.Param)
	})

	t.Run("null known recognition parameter clears an existing parameter", func(t *testing.T) {
		recognition := Recognition{Type: RecognitionTypeTemplateMatch, Param: &TemplateMatchParam{Template: []string{"old.png"}}}
		require.NoError(t, unmarshalJSON([]byte(`{"type":"TemplateMatch","param":null}`), &recognition))
		require.Equal(t, RecognitionTypeTemplateMatch, recognition.Type)
		require.Nil(t, recognition.Param)
	})

	t.Run("missing parameter replaces an existing action parameter with the whole object", func(t *testing.T) {
		action := Action{
			Type:  ActionTypeClick,
			Param: &ClickParam{Contact: 7},
		}
		require.NoError(t, unmarshalJSON([]byte(`{"type":"FutureAction"}`), &action))
		require.Equal(t, ActionType("FutureAction"), action.Type)
		raw, ok := action.Param.(*RawActionParam)
		require.True(t, ok, "missing param should decode the whole object for unknown types, got %T", action.Param)
		require.JSONEq(t, `{"type":"FutureAction"}`, string(*raw))
	})

	t.Run("null parameter replaces an existing recognition parameter", func(t *testing.T) {
		recognition := Recognition{
			Type:  RecognitionTypeDirectHit,
			Param: &DirectHitParam{},
		}
		require.NoError(t, unmarshalJSON([]byte(`{"type":"FutureRecognition","param":null}`), &recognition))
		raw, ok := recognition.Param.(*RawRecognitionParam)
		require.True(t, ok, "explicit null should replace the old parameter, got %T", recognition.Param)
		require.Equal(t, []byte("null"), []byte(*raw))
	})

	t.Run("invalid unknown parameter leaves action unchanged", func(t *testing.T) {
		action := Action{Type: ActionTypeClick, Param: &ClickParam{Contact: 7}}
		beforeParam := *action.Param.(*ClickParam)
		err := unmarshalJSON([]byte(`{"type":"FutureAction","param":{"broken":}}`), &action)
		require.Error(t, err)
		require.Equal(t, ActionTypeClick, action.Type)
		gotParam, ok := action.Param.(*ClickParam)
		require.True(t, ok)
		require.Equal(t, beforeParam, *gotParam)
	})

	t.Run("invalid unknown parameter leaves recognition unchanged", func(t *testing.T) {
		recognition := Recognition{Type: RecognitionTypeDirectHit, Param: &DirectHitParam{}}
		err := unmarshalJSON([]byte(`{"type":"FutureRecognition","param":{"broken":}}`), &recognition)
		require.Error(t, err)
		require.Equal(t, RecognitionTypeDirectHit, recognition.Type)
		_, ok := recognition.Param.(*DirectHitParam)
		require.True(t, ok)
	})
}

func TestPipelineV2KnownParamsRemainTypedAndValidate(t *testing.T) {
	t.Run("known action", func(t *testing.T) {
		var action Action
		require.NoError(t, unmarshalJSON([]byte(`{"type":"Click","param":{"contact":7}}`), &action))
		param, ok := action.Param.(*ClickParam)
		require.True(t, ok, "known action should remain typed, got %T", action.Param)
		require.Equal(t, 7, param.Contact)

		beforeParam := *param
		err := unmarshalJSON([]byte(`{"type":"LongPress","param":{"duration":"bad"}}`), &action)
		require.Error(t, err, "malformed known fields must fail")
		require.Equal(t, ActionTypeClick, action.Type)
		gotParam, ok := action.Param.(*ClickParam)
		require.True(t, ok)
		require.Equal(t, beforeParam, *gotParam)
	})

	t.Run("known recognition", func(t *testing.T) {
		var recognition Recognition
		require.NoError(t, unmarshalJSON([]byte(`{"type":"TemplateMatch","param":{"template":["icon.png"]}}`), &recognition))
		param, ok := recognition.Param.(*TemplateMatchParam)
		require.True(t, ok, "known recognition should remain typed, got %T", recognition.Param)
		require.Equal(t, StringList{"icon.png"}, param.Template)

		beforeParam := *param
		err := unmarshalJSON([]byte(`{"type":"ColorMatch","param":{"lower":["bad"]}}`), &recognition)
		require.Error(t, err, "malformed known fields must fail")
		require.Equal(t, RecognitionTypeTemplateMatch, recognition.Type)
		gotParam, ok := recognition.Param.(*TemplateMatchParam)
		require.True(t, ok)
		require.Equal(t, beforeParam, *gotParam)
	})
}

func TestPipelineV2UnknownNestedRecognitionRoundTrip(t *testing.T) {
	nestedUnknown := []byte(`{"type":"And","param":{"all_of":[{"sub_name":"future","recognition":{"type":"FutureRecognition","param":{"value":9007199254740993}}}]}}`)
	var decoded Recognition
	require.NoError(t, unmarshalJSON(nestedUnknown, &decoded))
	nestedAnd := decoded.Param.(*AndRecognitionParam)
	nestedRaw, ok := nestedAnd.AllOf[0].Inline.Param.(*RawRecognitionParam)
	require.True(t, ok, "unknown nested recognition should use RawRecognitionParam, got %T", nestedAnd.AllOf[0].Inline.Param)
	require.Equal(t, `{"value":9007199254740993}`, string(*nestedRaw))
	nestedRoundTrip, err := marshalJSON(&decoded)
	require.NoError(t, err)
	require.JSONEq(t, string(nestedUnknown), string(nestedRoundTrip))
}

func TestRawPipelineParamsMarshalAndUnmarshal(t *testing.T) {
	t.Run("action", func(t *testing.T) {
		valid := RawActionParam(`{"value":9007199254740993}`)
		encoded, err := json.Marshal(valid)
		require.NoError(t, err)
		require.Equal(t, string(valid), string(encoded))

		invalid := RawActionParam(`{"broken":}`)
		_, err = json.Marshal(invalid)
		require.Error(t, err, "invalid raw JSON must be rejected by MarshalJSON")

		input := []byte(`{"value":9007199254740993}`)
		var decoded RawActionParam
		require.NoError(t, json.Unmarshal(input, &decoded))
		require.Equal(t, string(input), string(decoded), "large integer must remain uninterpreted")
		input[0] = '['
		require.Equal(t, `{"value":9007199254740993}`, string(decoded), "UnmarshalJSON must copy its input")

		decoded = RawActionParam(`{"old":1}`)
		require.Error(t, json.Unmarshal([]byte(`{"broken":}`), &decoded))
		require.Equal(t, `{"old":1}`, string(decoded), "failed UnmarshalJSON must preserve its destination")
	})

	t.Run("recognition", func(t *testing.T) {
		valid := RawRecognitionParam(`{"value":9007199254740993}`)
		encoded, err := json.Marshal(valid)
		require.NoError(t, err)
		require.Equal(t, string(valid), string(encoded))

		invalid := RawRecognitionParam(`{"broken":}`)
		_, err = json.Marshal(invalid)
		require.Error(t, err, "invalid raw JSON must be rejected by MarshalJSON")

		input := []byte(`{"value":9007199254740993}`)
		var decoded RawRecognitionParam
		require.NoError(t, json.Unmarshal(input, &decoded))
		require.Equal(t, string(input), string(decoded), "large integer must remain uninterpreted")
		input[0] = '['
		require.Equal(t, `{"value":9007199254740993}`, string(decoded), "UnmarshalJSON must copy its input")

		decoded = RawRecognitionParam(`{"old":1}`)
		require.Error(t, json.Unmarshal([]byte(`{"broken":}`), &decoded))
		require.Equal(t, `{"old":1}`, string(decoded), "failed UnmarshalJSON must preserve its destination")
	})
}

func TestPipelineV2DirectHitROIJSON(t *testing.T) {
	rect := Rect{10, 20, 30, 40}
	recognition := &Recognition{
		Type:  RecognitionTypeDirectHit,
		Param: &DirectHitParam{ROI: NewTargetRect(rect)},
	}

	encoded, err := marshalJSON(recognition)
	require.NoError(t, err)
	require.JSONEq(t, `{"type":"DirectHit","param":{"roi":[10,20,30,40]}}`, string(encoded))

	var decoded Recognition
	require.NoError(t, unmarshalJSON(encoded, &decoded))
	param, ok := decoded.Param.(*DirectHitParam)
	require.True(t, ok)
	gotROI, err := param.ROI.AsRect()
	require.NoError(t, err)
	require.Equal(t, rect, gotROI)
}

func TestNeuralNetworkDetectParam_ConstructorClonesThreshold(t *testing.T) {
	threshold := []float64{0.25, 0}
	recognition := RecNeuralNetworkDetect(NeuralNetworkDetectParam{
		Model:     "detector.onnx",
		Threshold: threshold,
	})
	threshold[0] = 0.9
	param := recognition.Param.(*NeuralNetworkDetectParam)
	require.Equal(t, []float64{0.25, 0}, param.Threshold, "constructor must clone threshold slices")
}

func TestPipelineV2NativePressureRoundTrip(t *testing.T) {
	tests := []struct {
		name               string
		build              func(*int) *Action
		get                func(ActionParam) *int
		inheritUsesDefault bool
	}{
		{
			name: "Click",
			build: func(pressure *int) *Action {
				return ActClick(ClickParam{Target: NewTargetRect(Rect{1, 2, 3, 4}), Pressure: pressure})
			},
			get: func(param ActionParam) *int {
				return param.(*ClickParam).Pressure
			},
		},
		{
			name: "LongPress",
			build: func(pressure *int) *Action {
				return ActLongPress(LongPressParam{
					Target:   NewTargetRect(Rect{1, 2, 3, 4}),
					Duration: durationPointer(10 * time.Millisecond),
					Pressure: pressure,
				})
			},
			get: func(param ActionParam) *int {
				return param.(*LongPressParam).Pressure
			},
		},
		{
			name: "Swipe",
			build: func(pressure *int) *Action {
				return ActSwipe(SwipeParam{
					Begin:    NewTargetRect(Rect{1, 2, 3, 4}),
					End:      []Target{NewTargetRect(Rect{5, 6, 7, 8})},
					Duration: []time.Duration{10 * time.Millisecond},
					Pressure: pressure,
				})
			},
			get: func(param ActionParam) *int {
				return param.(*SwipeParam).Pressure
			},
		},
		{
			name: "MultiSwipe",
			build: func(pressure *int) *Action {
				return ActMultiSwipe(MultiSwipeItem{
					Begin:    NewTargetRect(Rect{1, 2, 3, 4}),
					End:      []Target{NewTargetRect(Rect{5, 6, 7, 8})},
					Duration: []time.Duration{10 * time.Millisecond},
					Pressure: pressure,
				})
			},
			get: func(param ActionParam) *int {
				return param.(*MultiSwipeParam).Swipes[0].Pressure
			},
			inheritUsesDefault: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := createResource(t)
			t.Cleanup(func() { require.NoError(t, res.Destroy()) })

			steps := []trinaryStep[int]{
				{name: "default", value: nil, want: 1},
				{name: "explicit zero", value: intPointer(0), want: 0},
				{name: "inherit zero", value: nil, want: 0},
				{name: "explicit nonzero", value: intPointer(37), want: 37},
				{name: "inherit nonzero", value: nil, want: 37},
			}
			if tc.inheritUsesDefault {
				steps[2].want = 1
				steps[4].want = 1
			}
			runTrinaryInheritance(t, steps, func(pressure *int) {
				require.NoError(t, res.OverridePipeline(map[string]*Node{
					"Pressure": NewNode("Pressure").SetAction(tc.build(pressure)),
				}))
			}, func(t *testing.T) int {
				node, err := res.GetNode("Pressure")
				require.NoError(t, err)
				require.NotNil(t, node.Action)
				pressure := tc.get(node.Action.Param)
				require.NotNil(t, pressure)
				return *pressure
			})
		})
	}
}

func TestPipelineV2NativeShellTimeoutRoundTrip(t *testing.T) {
	res := createResource(t)
	t.Cleanup(func() { require.NoError(t, res.Destroy()) })

	runTrinaryInheritance(t, []trinaryStep[time.Duration]{
		{name: "default", value: nil, want: 20 * time.Second},
		{name: "explicit zero", value: durationPointer(0), want: 0},
		{name: "inherit zero", value: nil, want: 0},
		{name: "explicit finite", value: durationPointer(1500 * time.Millisecond), want: 1500 * time.Millisecond},
		{name: "inherit finite", value: nil, want: 1500 * time.Millisecond},
		{name: "infinite", value: durationPointer(-time.Millisecond), want: -time.Millisecond},
	}, func(timeout *time.Duration) {
		require.NoError(t, res.OverridePipeline(map[string]*Node{
			"ShellTimeout": NewNode("ShellTimeout").SetAction(&Action{
				Type: ActionTypeShell,
				Param: &ShellParam{
					Cmd:          "echo pipeline-v2",
					ShellTimeout: timeout,
				},
			}),
		}))
	}, func(t *testing.T) time.Duration {
		node, err := res.GetNode("ShellTimeout")
		require.NoError(t, err)
		param, ok := node.Action.Param.(*ShellParam)
		require.True(t, ok)
		require.NotNil(t, param.ShellTimeout)
		return *param.ShellTimeout
	})
}

func TestPipelineV2NativeAndOrInlineRoundTrip(t *testing.T) {
	res := createResource(t)
	t.Cleanup(func() { require.NoError(t, res.Destroy()) })

	pipeline := map[string]*Node{
		"AndInline": NewNode("AndInline").SetRecognition(
			RecAnd(Inline(&Recognition{
				Type: RecognitionTypeDirectHit,
				Param: &DirectHitParam{
					ROI:       NewTargetRect(Rect{10, 20, 30, 40}),
					ROIOffset: &Rect{1, 2, 3, 4},
				},
			}, "direct")),
		),
		"OrInline": NewNode("OrInline").SetRecognition(
			RecOr(Inline(&Recognition{
				Type: RecognitionTypeDirectHit,
				Param: &DirectHitParam{
					ROI: NewTargetRect(Rect{50, 60, 70, 80}),
				},
			}, "direct")),
		),
	}
	require.NoError(t, res.OverridePipeline(pipeline))

	for _, name := range []string{"AndInline", "OrInline"} {
		t.Run(name, func(t *testing.T) {
			node, err := res.GetNode(name)
			require.NoError(t, err)
			require.NotNil(t, node.Recognition)
			switch node.Recognition.Type {
			case RecognitionTypeAnd:
				param, ok := node.Recognition.Param.(*AndRecognitionParam)
				require.True(t, ok)
				require.Len(t, param.AllOf, 1)
				inline := param.AllOf[0].Inline
				require.NotNil(t, inline)
				require.Equal(t, "direct", inline.SubName)
				direct, ok := inline.Param.(*DirectHitParam)
				require.True(t, ok)
				gotROI, err := direct.ROI.AsRect()
				require.NoError(t, err)
				require.Equal(t, Rect{10, 20, 30, 40}, gotROI)
				require.Equal(t, &Rect{1, 2, 3, 4}, direct.ROIOffset)
			case RecognitionTypeOr:
				param, ok := node.Recognition.Param.(*OrRecognitionParam)
				require.True(t, ok)
				require.Len(t, param.AnyOf, 1)
				inline := param.AnyOf[0].Inline
				require.NotNil(t, inline)
				require.Equal(t, "direct", inline.SubName)
				direct, ok := inline.Param.(*DirectHitParam)
				require.True(t, ok)
				gotROI, err := direct.ROI.AsRect()
				require.NoError(t, err)
				require.Equal(t, Rect{50, 60, 70, 80}, gotROI)
			default:
				t.Fatalf("unexpected recognition type %q", node.Recognition.Type)
			}
		})
	}
}

func TestPipelineUnmarshalIgnoresMetadata(t *testing.T) {
	const input = `{
		"$schema": "pipeline.schema.json",
		"$comment": "ignored metadata",
		"$disabled": {"anchor": null},
		"$empty": null,
		"A": {"anchor": "Start"}
	}`
	var pipeline Pipeline
	require.NoError(t, json.Unmarshal([]byte(input), &pipeline))
	require.Equal(t, 1, pipeline.Len())
	node, ok := pipeline.GetNode("A")
	require.True(t, ok)
	require.Equal(t, &Node{Name: "A", Anchor: map[string]string{"Start": "A"}}, node)

	encoded, err := json.Marshal(&pipeline)
	require.NoError(t, err)
	require.JSONEq(t, `{"A":{"anchor":{"Start":"A"}}}`, string(encoded))
}

func TestPipelineUnmarshalAnchorShorthand(t *testing.T) {
	t.Run("shorthand forms resolve against the node name", func(t *testing.T) {
		var pipeline Pipeline
		require.NoError(t, json.Unmarshal([]byte(`{
			"String": {"anchor": "A"},
			"List": {"anchor": ["A", "B"]},
			"EmptyName": {"anchor": ""},
			"EmptyList": {"anchor": []},
			"Duplicate": {"anchor": ["A", "", "A"]},
			"Objects": {"anchor": {"A": "Missing", "B": ""}},
			"Plain": {}
		}`), &pipeline))
		require.Equal(t, 7, pipeline.Len())
		for name, want := range map[string]map[string]string{
			"String":    {"A": "String"},
			"List":      {"A": "List", "B": "List"},
			"EmptyName": {"": "EmptyName"},
			"EmptyList": {},
			"Duplicate": {"A": "Duplicate", "": "Duplicate"},
			"Objects":   {"A": "Missing", "B": ""},
			"Plain":     nil,
		} {
			node, ok := pipeline.GetNode(name)
			require.True(t, ok, name)
			require.Equal(t, name, node.Name, name)
			require.Equal(t, want, node.Anchor, name)
		}
	})

	t.Run("empty list normalizes and encodes as an empty object", func(t *testing.T) {
		var pipeline Pipeline
		require.NoError(t, json.Unmarshal([]byte(`{"N": {"anchor": []}}`), &pipeline))
		node, ok := pipeline.GetNode("N")
		require.True(t, ok)
		require.NotNil(t, node.Anchor)
		require.Empty(t, node.Anchor)
		encoded, err := json.Marshal(&pipeline)
		require.NoError(t, err)
		require.JSONEq(t, `{"N":{"anchor":{}}}`, string(encoded))

		var roundTrip Pipeline
		require.NoError(t, json.Unmarshal(encoded, &roundTrip))
		require.Equal(t, pipeline, roundTrip)
	})

	t.Run("v1 flat nodes resolve anchors the same way and re-encode as v2", func(t *testing.T) {
		var pipeline Pipeline
		require.NoError(t, json.Unmarshal([]byte(`{
			"N": {"recognition": "DirectHit", "action": "Command", "exec": "sh", "args": "-c", "anchor": "A"}
		}`), &pipeline))
		node, ok := pipeline.GetNode("N")
		require.True(t, ok)
		require.Equal(t, map[string]string{"A": "N"}, node.Anchor)
		cmd, ok := node.Action.Param.(*CommandParam)
		require.True(t, ok)
		require.Equal(t, []string{"-c"}, cmd.Args)
		encoded, err := json.Marshal(&pipeline)
		require.NoError(t, err)
		require.JSONEq(t, `{"N": {
			"recognition": {"type": "DirectHit", "param": {}},
			"action": {"type": "Command", "param": {"exec": "sh", "args": ["-c"]}},
			"anchor": {"A": "N"}
		}}`, string(encoded), "re-encoding emits the object form")
	})

	t.Run("standalone Node still rejects the shorthand forms", func(t *testing.T) {
		for _, payload := range []string{`{"anchor": "A"}`, `{"anchor": ["A", "B"]}`} {
			node := Node{Name: "keep", Anchor: map[string]string{"A": "M"}}
			require.Error(t, json.Unmarshal([]byte(payload), &node))
			require.Equal(t, Node{Name: "keep", Anchor: map[string]string{"A": "M"}}, node)
		}
	})

	t.Run("null and malformed anchors are rejected with invariance", func(t *testing.T) {
		seedPipeline := func() *Pipeline {
			return NewPipeline().AddNode(NewNode("Keep").
				SetAnchor(map[string]string{"A": "M"}).
				SetRecognition(RecDirectHit()).
				SetAction(ActDoNothing()).
				SetNext([]NextItem{{Name: "Next", Anchor: true}}).
				SetEnabled(false).
				SetRateLimit(10 * time.Millisecond).
				SetFocus("keep focus").
				SetAttach(map[string]any{"keep": "value"}))
		}
		for name, payload := range map[string]string{
			"null anchor":   `{"N": {"anchor": null}}`,
			"number anchor": `{"N": {"anchor": 1}}`,
			"bool anchor":   `{"N": {"anchor": true}}`,
			"null entry":    `{"N": {"anchor": ["A", null]}}`,
			"number entry":  `{"N": {"anchor": ["A", 1]}}`,
			"bool entry":    `{"N": {"anchor": ["A", true]}}`,
			"object entry":  `{"N": {"anchor": ["A", {}]}}`,
			"array entry":   `{"N": {"anchor": ["A", []]}}`,
			"bad node":      `{"N": {"anchor": "A", "next": "X", "rate_limit": "fast"}}`,
			"not an object": `{"N": 5}`,
			"mixed nodes":   `{"Good": {"anchor": "A"}, "N": {"anchor": ["A", true]}}`,
		} {
			t.Run(name, func(t *testing.T) {
				seeded := seedPipeline()
				before := seedPipeline()
				originalNode, ok := seeded.GetNode("Keep")
				require.True(t, ok)
				require.Error(t, json.Unmarshal([]byte(payload), seeded), payload)
				require.Equal(t, before, seeded, "all state, including Name, must be preserved")
				node, ok := seeded.GetNode("Keep")
				require.True(t, ok)
				require.Same(t, originalNode, node)
			})
		}
	})

	t.Run("successful decoding replaces existing nodes", func(t *testing.T) {
		pipeline := NewPipeline().AddNode(NewNode("Keep").SetAnchor(map[string]string{"Old": "Keep"}))
		require.NoError(t, json.Unmarshal([]byte(`{"N": {"anchor": "A"}}`), pipeline))
		require.False(t, pipeline.HasNode("Keep"))
		require.Equal(t, 1, pipeline.Len())
		node, ok := pipeline.GetNode("N")
		require.True(t, ok)
		require.Equal(t, &Node{Name: "N", Anchor: map[string]string{"A": "N"}}, node)

		require.NoError(t, json.Unmarshal([]byte(`{"N": {"anchor": ["B", "C"]}, "Plain": {}}`), pipeline))
		require.Equal(t, 2, pipeline.Len())
		node, ok = pipeline.GetNode("N")
		require.True(t, ok)
		require.Equal(t, &Node{Name: "N", Anchor: map[string]string{"B": "N", "C": "N"}}, node)
		node, ok = pipeline.GetNode("Plain")
		require.True(t, ok)
		require.Equal(t, &Node{Name: "Plain"}, node)
	})

	t.Run("null decodes to an empty pipeline", func(t *testing.T) {
		var pipeline Pipeline
		require.NoError(t, json.Unmarshal([]byte(`null`), &pipeline))
		require.Equal(t, 0, pipeline.Len())
	})
}

func TestNodeAnchorJSONPresence(t *testing.T) {
	for _, tc := range []struct {
		name   string
		input  string
		anchor map[string]string
	}{
		{name: "omitted", input: `{}`},
		{name: "empty object", input: `{"anchor":{}}`, anchor: map[string]string{}},
		{name: "nonempty object", input: `{"anchor":{"A":"N","B":""}}`, anchor: map[string]string{"A": "N", "B": ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			decoded := Node{Name: "Old", Anchor: map[string]string{"Old": "Old"}}
			require.NoError(t, json.Unmarshal([]byte(tc.input), &decoded))
			require.Equal(t, Node{Anchor: tc.anchor}, decoded, "decoding replaces prior state and preserves anchor presence")
			for name, node := range map[string]*Node{
				"decoded": &decoded,
				"built":   NewNode("N").SetAnchor(tc.anchor),
			} {
				t.Run(name, func(t *testing.T) {
					encoded, err := json.Marshal(node)
					require.NoError(t, err)
					require.JSONEq(t, tc.input, string(encoded))
				})
			}
		})
	}
}

func TestPipelineV2NativeAnchorOverrides(t *testing.T) {
	rawResource := createResource(t)
	t.Cleanup(func() { require.NoError(t, rawResource.Destroy()) })
	pipelineResource := createResource(t)
	t.Cleanup(func() { require.NoError(t, pipelineResource.Destroy()) })
	nodeResource := createResource(t)
	t.Cleanup(func() { require.NoError(t, nodeResource.Destroy()) })

	for _, tc := range []struct {
		name   string
		input  string
		anchor map[string]string
	}{
		{name: "omitted inherits", input: `{"N":{}}`, anchor: map[string]string{"Old": "N"}},
		{name: "empty list clears configuration", input: `{"N":{"anchor":[]}}`, anchor: map[string]string{}},
		{name: "empty object clears configuration", input: `{"N":{"anchor":{}}}`, anchor: map[string]string{}},
		{name: "nonempty object replaces configuration", input: `{"N":{"anchor":{"New":"Missing","Clear":""}}}`, anchor: map[string]string{"New": "Missing", "Clear": ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, resource := range []*Resource{rawResource, pipelineResource, nodeResource} {
				require.NoError(t, resource.OverridePipeline(`{"N":{"anchor":{"Old":"N"}}}`))
			}
			require.NoError(t, rawResource.OverridePipeline(tc.input))
			var pipeline Pipeline
			require.NoError(t, json.Unmarshal([]byte(tc.input), &pipeline))
			require.NoError(t, pipelineResource.OverridePipeline(&pipeline))
			node, ok := pipeline.GetNode("N")
			require.True(t, ok)
			encodedNode, err := json.Marshal(node)
			require.NoError(t, err)
			require.NoError(t, nodeResource.OverridePipeline(map[string]json.RawMessage{"N": encodedNode}))

			rawNode, err := rawResource.GetNode("N")
			require.NoError(t, err)
			require.Equal(t, tc.anchor, rawNode.Anchor, "native input establishes inheritance or replacement")
			for name, resource := range map[string]*Resource{
				"Pipeline encoding":        pipelineResource,
				"standalone Node encoding": nodeResource,
			} {
				typedNode, err := resource.GetNode("N")
				require.NoError(t, err)
				require.Equal(t, rawNode, typedNode, "%s must preserve the native override behavior", name)
			}
		})
	}
}

func TestPipelineV2NativeAnchorShorthandRoundTrip(t *testing.T) {
	const payload = `{
		"String": {"anchor": "A"},
		"List": {"anchor": ["A", "B"]},
		"EmptyName": {"anchor": ""},
		"Duplicate": {"anchor": ["A", "", "A"]}
	}`
	var pipeline Pipeline
	require.NoError(t, json.Unmarshal([]byte(payload), &pipeline))

	rawResource := createResource(t)
	t.Cleanup(func() { require.NoError(t, rawResource.Destroy()) })
	typedResource := createResource(t)
	t.Cleanup(func() { require.NoError(t, typedResource.Destroy()) })
	require.NoError(t, rawResource.OverridePipeline(payload))
	require.NoError(t, typedResource.OverridePipeline(&pipeline))

	for _, name := range []string{"String", "List", "EmptyName", "Duplicate"} {
		t.Run(name, func(t *testing.T) {
			rawNode, err := rawResource.GetNode(name)
			require.NoError(t, err)
			typedNode, err := typedResource.GetNode(name)
			require.NoError(t, err)
			require.Equal(t, rawNode, typedNode, "typed normalization must preserve native behavior")
			decoded, ok := pipeline.GetNode(name)
			require.True(t, ok)
			require.Equal(t, name, decoded.Name)
			require.Equal(t, decoded.Anchor, rawNode.Anchor)
		})
	}
}

func TestPipelinePointMethodsRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		action *Action
		param  string
	}{
		{ActClick(ClickParam{TargetMethod: PointMethodCenter}),
			`{"target_method":"Center"}`},
		{ActLongPress(LongPressParam{TargetMethod: PointMethodUniform}),
			`{"target_method":"Uniform"}`},
		{ActTouchDown(TouchDownParam{TargetMethod: PointMethodUniformInset}),
			`{"target_method":"UniformInset"}`},
		{ActTouchMove(TouchMoveParam{TargetMethod: PointMethodGaussian}),
			`{"target_method":"Gaussian"}`},
		{ActScroll(ScrollParam{TargetMethod: PointMethodCenter}),
			`{"target_method":"Center"}`},
		{ActSwipe(SwipeParam{BeginMethod: PointMethodCenter, EndMethod: PointMethodUniformInset}),
			`{"begin_method":"Center","end_method":"UniformInset"}`},
		{ActMultiSwipe(MultiSwipeItem{BeginMethod: PointMethodUniform, EndMethod: PointMethodGaussian}),
			`{"swipes":[{"begin_method":"Uniform","end_method":"Gaussian"}]}`},
	} {
		t.Run(string(tc.action.Type), func(t *testing.T) {
			encoded, err := json.Marshal(tc.action)
			require.NoError(t, err)
			require.JSONEq(t, `{"type":"`+string(tc.action.Type)+`","param":`+tc.param+`}`, string(encoded))
			var decoded Action
			require.NoError(t, json.Unmarshal(encoded, &decoded))
			require.Equal(t, *tc.action, decoded)
		})
	}
}

func TestPipelineBindTargetRoundTrip(t *testing.T) {
	timeout := int32(0)
	want := BindTargetParam{Win32: Win32Target{Method: "Window", WindowRegex: "^Example Game$"}, BindTimeout: &timeout}
	const param = `{"win32":{"method":"Window","window_regex":"^Example Game$"},"bind_timeout":0}`
	encoded, err := json.Marshal(ActBindTarget(want))
	require.NoError(t, err)
	require.JSONEq(t, `{"type":"BindTarget","param":`+param+`}`, string(encoded))
	var node Node
	require.NoError(t, json.Unmarshal([]byte(`{"action":"BindTarget","win32":{"method":"Window","window_regex":"^Example Game$"},"bind_timeout":0}`), &node))
	require.Equal(t, &want, node.Action.Param)
}

func TestPipelineAppTargets(t *testing.T) {
	const windowed = `"C:\Program Files\Example\Example.exe" --windowed`
	pipeline := NewPipeline().
		AddNode(NewNode("Launch").SetAction(ActStartApp(windowed))).
		AddNode(NewNode("Stop").SetAction(ActStopApp("Example.exe")))
	encoded, err := json.Marshal(pipeline)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"Launch":{"action":{"type":"StartApp","param":{"package":"\"C:\\Program Files\\Example\\Example.exe\" --windowed"}}},
		"Stop":{"action":{"type":"StopApp","param":{"package":"Example.exe"}}}
	}`, string(encoded))
}

func TestNode_AnchorFields(t *testing.T) {
	t.Run("add and remove anchor", func(t *testing.T) {
		node := NewNode("test")
		require.NotNil(t, node)

		node.AddAnchor("test1")
		node.AddAnchor("test1")
		require.Equal(t, map[string]string{"test1": "test"}, node.Anchor)

		node.AddAnchor("test2")
		require.Equal(t, map[string]string{"test1": "test", "test2": "test"}, node.Anchor)

		node.RemoveAnchor("test1")
		require.Equal(t, map[string]string{"test2": "test"}, node.Anchor)

		node.RemoveAnchor("test1")
		require.Equal(t, map[string]string{"test2": "test"}, node.Anchor)
	})

	t.Run("set target and clear", func(t *testing.T) {
		node := NewNode("test")
		require.NotNil(t, node)

		node.SetAnchorTarget("anchorA", "NodeA")
		node.SetAnchorTarget("anchorB", "NodeB")
		require.Equal(t, map[string]string{
			"anchorA": "NodeA",
			"anchorB": "NodeB",
		}, node.Anchor)

		node.ClearAnchor("anchorA")
		require.Equal(t, map[string]string{
			"anchorA": "",
			"anchorB": "NodeB",
		}, node.Anchor)
	})
}

func TestParamDecodeReuse_PreservesOmittedFields(t *testing.T) {
	boolPtr := func(value bool) *bool { return &value }
	cases := []struct {
		name     string
		newParam func() any
		input    string
		want     any
	}{
		{
			name:     "ClickKey",
			newParam: func() any { return &ClickKeyParam{Key: []int{65, 66}} },
			input:    `{"key":0}`,
			want:     &ClickKeyParam{Key: []int{0}},
		},
		{
			name:     "KeyDown",
			newParam: func() any { return &KeyDownParam{Key: 65, AutoUp: boolPtr(true)} },
			input:    `{"auto_up":false}`,
			want:     &KeyDownParam{Key: 65, AutoUp: boolPtr(false)},
		},
		{
			name:     "KeyUp",
			newParam: func() any { return &KeyUpParam{Key: 65, AutoUp: boolPtr(true)} },
			input:    `{"key":0}`,
			want:     &KeyUpParam{Key: 0, AutoUp: boolPtr(true)},
		},
		{
			name: "Command",
			newParam: func() any {
				return &CommandParam{Exec: "python3", Args: []string{"old.py"}, Detach: true}
			},
			input: `{"args":"new.py"}`,
			want:  &CommandParam{Exec: "python3", Args: []string{"new.py"}, Detach: true},
		},
		{
			name: "CustomAction",
			newParam: func() any {
				return &CustomActionParam{
					Target: NewTargetString("NodeA"), TargetOffset: Rect{1, 2, 3, 4},
					CustomAction: "old", CustomActionParam: map[string]any{"id": json.Number("9007199254740993")},
				}
			},
			input: `{"custom_action":"new"}`,
			want: &CustomActionParam{
				Target: NewTargetString("NodeA"), TargetOffset: Rect{1, 2, 3, 4},
				CustomAction: "new", CustomActionParam: map[string]any{"id": json.Number("9007199254740993")},
			},
		},
		{
			name: "ColorMatch",
			newParam: func() any {
				return &ColorMatchParam{
					ROI: NewTargetString("NodeA"), ROIOffset: Rect{1, 2, 3, 4}, Method: ColorMatchMethodHSV,
					Lower: [][]int{{10, 20, 30}}, Upper: [][]int{{40, 50, 60}}, Count: 7,
					OrderBy: ColorMatchOrderByScore, Index: 2, Connected: true,
				}
			},
			input: `{"count":0}`,
			want: &ColorMatchParam{
				ROI: NewTargetString("NodeA"), ROIOffset: Rect{1, 2, 3, 4}, Method: ColorMatchMethodHSV,
				Lower: [][]int{{10, 20, 30}}, Upper: [][]int{{40, 50, 60}}, Count: 0,
				OrderBy: ColorMatchOrderByScore, Index: 2, Connected: true,
			},
		},
		{
			name: "OCR",
			newParam: func() any {
				return &OCRParam{
					ROI: NewTargetString("NodeA"), ROIOffset: Rect{1, 2, 3, 4}, Expected: StringList{"old"},
					Threshold: 0.7, Replace: [][2]string{{"old", "fixed"}}, OrderBy: OCROrderByExpected,
					Index: 2, OnlyRec: true, Model: "custom", ColorFilter: "ColorNode",
				}
			},
			input: `{"threshold":0}`,
			want: &OCRParam{
				ROI: NewTargetString("NodeA"), ROIOffset: Rect{1, 2, 3, 4}, Expected: StringList{"old"},
				Threshold: 0, EmitZeroThreshold: true, Replace: [][2]string{{"old", "fixed"}}, OrderBy: OCROrderByExpected,
				Index: 2, OnlyRec: true, Model: "custom", ColorFilter: "ColorNode",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, input := range []string{`{}`, `null`} {
				param := tc.newParam()
				require.NoError(t, json.Unmarshal([]byte(input), param))
				require.Equal(t, tc.newParam(), param, "input %s must preserve every existing field", input)
			}

			param := tc.newParam()
			require.NoError(t, json.Unmarshal([]byte(tc.input), param))
			require.Equal(t, tc.want, param, "provided fields must replace existing values while omitted fields are preserved")
		})
	}

	t.Run("CustomAction parameter replacement preserves the old map", func(t *testing.T) {
		shared := map[string]any{"old": json.Number("1")}
		param := CustomActionParam{CustomAction: "handler", CustomActionParam: shared}
		require.NoError(t, json.Unmarshal([]byte(`{"custom_action_param":{"id":9007199254740993}}`), &param))
		require.Equal(t, CustomActionParam{
			CustomAction: "handler", CustomActionParam: map[string]any{"id": json.Number("9007199254740993")},
		}, param)
		require.Equal(t, map[string]any{"old": json.Number("1")}, shared)
	})
}

func TestParamDecodeReuse_OCRAliases(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
		want  StringList
	}{
		{"text replaces seeded expected", `{"text":"new"}`, StringList{"new"}},
		{"expected wins over text", `{"text":"alias","expected":"canonical"}`, StringList{"canonical"}},
		{"empty expected wins over text", `{"text":"alias","expected":[]}`, StringList{}},
		{"canonical expected ignores invalid text", `{"expected":"canonical","text":7}`, StringList{"canonical"}},
		{"text null clears seeded expected", `{"text":null}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			param := OCRParam{Expected: StringList{"old"}, Model: "custom"}
			require.NoError(t, json.Unmarshal([]byte(tc.input), &param))
			require.Equal(t, tc.want, param.Expected)
			require.Equal(t, "custom", param.Model)
		})
	}

	t.Run("invalid text alias preserves receiver", func(t *testing.T) {
		param := OCRParam{Expected: StringList{"old"}, Threshold: 0.7, Model: "custom"}
		require.Error(t, json.Unmarshal([]byte(`{"text":7,"threshold":0.2,"model":"new"}`), &param))
		require.Equal(t, OCRParam{Expected: StringList{"old"}, Threshold: 0.7, Model: "custom"}, param)
	})
}

func TestParamDecodeReuse_ErrorPreservesReceiverAndSharedValues(t *testing.T) {
	cases := []struct {
		name  string
		new   func() (param, shared any)
		input string
	}{
		{
			name: "ClickKey",
			new: func() (any, any) {
				keys := []int{65, 66}
				return &ClickKeyParam{Key: keys}, keys
			},
			input: `{"key":[67,"bad"]}`,
		},
		{
			name: "KeyDown",
			new: func() (any, any) {
				autoUp := true
				return &KeyDownParam{Key: 65, AutoUp: &autoUp}, &autoUp
			},
			input: `{"auto_up":false,"key":"bad"}`,
		},
		{
			name: "KeyUp",
			new: func() (any, any) {
				autoUp := true
				return &KeyUpParam{Key: 65, AutoUp: &autoUp}, &autoUp
			},
			input: `{"auto_up":false,"key_code":"bad"}`,
		},
		{
			name: "Command",
			new: func() (any, any) {
				args := []string{"old.py"}
				return &CommandParam{Exec: "python3", Args: args, Detach: true}, args
			},
			input: `{"args":["new.py"],"detach":false,"exec":7}`,
		},
		{
			name: "CustomAction",
			new: func() (any, any) {
				custom := map[string]any{"id": json.Number("9007199254740993")}
				return &CustomActionParam{
					Target: NewTargetString("NodeA"), TargetOffset: Rect{1, 2, 3, 4},
					CustomAction: "old", CustomActionParam: custom,
				}, custom
			},
			input: `{"custom_action":"new","target":true,"custom_action_param":{"id":1},"target_offset":[1,2,3]}`,
		},
		{
			name: "ColorMatch",
			new: func() (any, any) {
				lower, upper := [][]int{{10, 20, 30}}, [][]int{{40, 50, 60}}
				return &ColorMatchParam{
					ROI: NewTargetString("NodeA"), ROIOffset: Rect{1, 2, 3, 4}, Method: ColorMatchMethodHSV,
					Lower: lower, Upper: upper, Count: 7, OrderBy: ColorMatchOrderByScore, Index: 2, Connected: true,
				}, [][][]int{lower, upper}
			},
			input: `{"roi":true,"lower":[1,2,3],"count":0,"upper":[[4,"bad",6]]}`,
		},
		{
			name: "OCR",
			new: func() (any, any) {
				expected, replace := StringList{"old"}, [][2]string{{"old", "fixed"}}
				return &OCRParam{
					ROI: NewTargetString("NodeA"), ROIOffset: Rect{1, 2, 3, 4}, Expected: expected,
					Threshold: 0.7, Replace: replace, OrderBy: OCROrderByExpected,
					Index: 2, OnlyRec: true, Model: "custom", ColorFilter: "ColorNode",
				}, []any{expected, replace}
			},
			input: `{"roi":true,"expected":"new","replace":["new","fixed"],"model":"new","threshold":"bad"}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			param, shared := tc.new()
			wantParam, wantShared := tc.new()
			require.Error(t, json.Unmarshal([]byte(tc.input), param))
			require.Equal(t, wantParam, param, "a decode error must preserve all existing fields")
			require.Equal(t, wantShared, shared, "a decode error must preserve data shared with the caller")
		})
	}
}

func TestParamDecodeReuse_NullSemantics(t *testing.T) {
	for _, tc := range []struct {
		name string
		new  func() any
		want any
	}{
		{"KeyDown AutoUp", func() any { autoUp := true; return &KeyDownParam{Key: 65, AutoUp: &autoUp} }, &KeyDownParam{Key: 65}},
		{"KeyUp AutoUp", func() any { autoUp := true; return &KeyUpParam{Key: 65, AutoUp: &autoUp} }, &KeyUpParam{Key: 65}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			param := tc.new()
			require.NoError(t, json.Unmarshal([]byte(`{"auto_up":null}`), param))
			require.Equal(t, tc.want, param)
		})
	}
	t.Run("omitted AutoUp stays nil", func(t *testing.T) {
		param := KeyDownParam{Key: 65}
		require.NoError(t, json.Unmarshal([]byte(`{"key_code":66}`), &param))
		require.Equal(t, KeyDownParam{Key: 66}, param)
	})
	t.Run("expected null stays invalid", func(t *testing.T) {
		param := OCRParam{Expected: StringList{"old"}, Model: "custom"}
		require.Error(t, json.Unmarshal([]byte(`{"model":"new","expected":null,"text":"alias"}`), &param))
		require.Equal(t, OCRParam{Expected: StringList{"old"}, Model: "custom"}, param)
	})
	t.Run("custom parameter null clears only that field", func(t *testing.T) {
		param := CustomActionParam{CustomAction: "old", CustomActionParam: map[string]any{"id": json.Number("1")}}
		require.NoError(t, json.Unmarshal([]byte(`{"custom_action_param":null}`), &param))
		require.Equal(t, CustomActionParam{CustomAction: "old"}, param)
	})
}
