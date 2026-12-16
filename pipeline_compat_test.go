package maa

import (
	"encoding/json"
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
}

func TestNode_V1StringWithoutParams(t *testing.T) {
	var node Node
	require.NoError(t, json.Unmarshal([]byte(`{"recognition": "TemplateMatch", "action": "Click"}`), &node))
	require.Equal(t, RecognitionTypeTemplateMatch, node.Recognition.Type)
	require.Equal(t, &TemplateMatchParam{}, node.Recognition.Param)
	require.Equal(t, ActionTypeClick, node.Action.Type)
	require.Equal(t, &ClickParam{}, node.Action.Param)
}

func TestNode_V1FailureInvariance(t *testing.T) {
	rateLimit := int64(100)
	node := Node{Next: []NextItem{{Name: "keep"}}, RateLimit: &rateLimit}
	require.Error(t, json.Unmarshal([]byte(`{"recognition": "ColorMatch", "lower": "x"}`), &node))
	require.Equal(t, []NextItem{{Name: "keep"}}, node.Next)
	require.Equal(t, int64(100), *node.RateLimit)
	require.Nil(t, node.Recognition)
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
	t.Run("click key scalar and list", func(t *testing.T) {
		var action Action
		require.NoError(t, json.Unmarshal([]byte(`{"type":"ClickKey","param":{"key":27}}`), &action))
		require.Equal(t, []int{27}, action.Param.(*ClickKeyParam).Key)
		require.NoError(t, json.Unmarshal([]byte(`{"type":"ClickKey","param":{"key":[27,28]}}`), &action))
		require.Equal(t, []int{27, 28}, action.Param.(*ClickKeyParam).Key)
	})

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
	t.Run("flat single rows normalize to one row", func(t *testing.T) {
		var recognition Recognition
		require.NoError(t, json.Unmarshal([]byte(`{"type":"ColorMatch","param":{"lower":[1,2,3],"upper":[9,9,9]}}`), &recognition))
		color, ok := recognition.Param.(*ColorMatchParam)
		require.True(t, ok)
		require.Equal(t, [][]int{{1, 2, 3}}, color.Lower)
		require.Equal(t, [][]int{{9, 9, 9}}, color.Upper)
	})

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

func TestOCRShorthandNormalization(t *testing.T) {
	t.Run("deprecated text alias maps to expected", func(t *testing.T) {
		var recognition Recognition
		require.NoError(t, json.Unmarshal([]byte(`{"type":"OCR","param":{"text":"Account"}}`), &recognition))
		ocr, ok := recognition.Param.(*OCRParam)
		require.True(t, ok)
		require.Equal(t, StringList{"Account"}, ocr.Expected)
	})

	t.Run("expected wins over text", func(t *testing.T) {
		var recognition Recognition
		require.NoError(t, json.Unmarshal([]byte(`{"type":"OCR","param":{"expected":["A"],"text":["B"]}}`), &recognition))
		ocr, ok := recognition.Param.(*OCRParam)
		require.True(t, ok)
		require.Equal(t, StringList{"A"}, ocr.Expected)
	})

	t.Run("text null is harmless and scalar text normalizes", func(t *testing.T) {
		var recognition Recognition
		require.NoError(t, json.Unmarshal([]byte(`{"type":"OCR","param":{"text":null}}`), &recognition))
		require.Nil(t, recognition.Param.(*OCRParam).Expected)
	})

	t.Run("single replace pair normalizes", func(t *testing.T) {
		var recognition Recognition
		require.NoError(t, json.Unmarshal([]byte(`{"type":"OCR","param":{"replace":["old","new"]}}`), &recognition))
		ocr, ok := recognition.Param.(*OCRParam)
		require.True(t, ok)
		require.Equal(t, [][2]string{{"old", "new"}}, ocr.Replace)
	})
}

func TestWaitFreezesShorthandAtNodeLevel(t *testing.T) {
	var node Node
	require.NoError(t, json.Unmarshal([]byte(`{"pre_wait_freezes": 1000, "post_wait_freezes": {"time": 500}}`), &node))
	require.Equal(t, &WaitFreezesParam{Time: time.Second}, node.PreWaitFreezes)
	require.Equal(t, &WaitFreezesParam{Time: 500 * time.Millisecond}, node.PostWaitFreezes)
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

func TestCommandArgsShorthand(t *testing.T) {
	t.Run("scalar argument normalizes to a one-element array", func(t *testing.T) {
		var action Action
		require.NoError(t, json.Unmarshal([]byte(`{"type":"Command","param":{"exec":"sh","args":"-c"}}`), &action))
		require.Equal(t, []string{"-c"}, action.Param.(*CommandParam).Args)
	})

	t.Run("v1 flat form normalizes and re-encodes nested", func(t *testing.T) {
		var nodes map[string]*Node
		require.NoError(t, json.Unmarshal([]byte(`{"N":{"action":"Command","exec":"sh","args":"-c"}}`), &nodes))
		cmd, ok := nodes["N"].Action.Param.(*CommandParam)
		require.True(t, ok)
		require.Equal(t, "sh", cmd.Exec)
		require.Equal(t, []string{"-c"}, cmd.Args)
		encoded, err := json.Marshal(nodes)
		require.NoError(t, err)
		require.JSONEq(t, `{"N":{"action":{"type":"Command","param":{"exec":"sh","args":["-c"]}}}}`, string(encoded))
	})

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

		param := CommandParam{Exec: "sh", Args: []string{"keep"}, Detach: true}
		paramBefore := param
		require.Error(t, json.Unmarshal([]byte(`{"args":[1]}`), &param))
		require.Equal(t, paramBefore, param)
	})
}

func TestInlineSubV1StringRecognition(t *testing.T) {
	var recognition Recognition
	require.NoError(t, json.Unmarshal([]byte(`{"type":"And","param":{"all_of":[
		{"sub_name":"s","recognition":"ColorMatch","lower":[[1,2,3]]}]}}`), &recognition))
	and, ok := recognition.Param.(*AndRecognitionParam)
	require.True(t, ok)
	require.Len(t, and.AllOf, 1)
	item := and.AllOf[0]
	require.Equal(t, "s", item.Inline.SubName)
	require.Equal(t, RecognitionTypeColorMatch, item.Inline.Recognition.Type)
	color, ok := item.Inline.Recognition.Param.(*ColorMatchParam)
	require.True(t, ok, "v1 sub flat fields should decode typed, got %T", item.Inline.Recognition.Param)
	require.Equal(t, [][]int{{1, 2, 3}}, color.Lower)
}

func TestRecognition_AbsentParamFallsBackToObject(t *testing.T) {
	t.Run("flat fields decode into the typed param", func(t *testing.T) {
		var recognition Recognition
		require.NoError(t, json.Unmarshal([]byte(`{"type":"ColorMatch","lower":[[1,2,3]],"upper":[[9,9,9]]}`), &recognition))
		param, ok := recognition.Param.(*ColorMatchParam)
		require.True(t, ok, "flat fields should decode into the typed param, got %T", recognition.Param)
		require.Equal(t, [][]int{{1, 2, 3}}, param.Lower)
		require.Equal(t, [][]int{{9, 9, 9}}, param.Upper)
	})

	t.Run("flat fields survive a re-encode in nested form", func(t *testing.T) {
		var recognition Recognition
		require.NoError(t, json.Unmarshal([]byte(`{"type":"ColorMatch","lower":[[1,2,3]],"upper":[[9,9,9]]}`), &recognition))
		encoded, err := json.Marshal(&recognition)
		require.NoError(t, err)
		require.JSONEq(t, `{"type":"ColorMatch","param":{"lower":[[1,2,3]],"upper":[[9,9,9]]}}`, string(encoded))
	})

	t.Run("known type without any fields decodes a zero param", func(t *testing.T) {
		var recognition Recognition
		require.NoError(t, json.Unmarshal([]byte(`{"type":"TemplateMatch"}`), &recognition))
		require.Equal(t, &TemplateMatchParam{}, recognition.Param)
	})

	t.Run("explicit param wins over flat fields", func(t *testing.T) {
		var recognition Recognition
		require.NoError(t, json.Unmarshal([]byte(`{"type":"ColorMatch","lower":[[9,9,9]],"param":{"count":5}}`), &recognition))
		param, ok := recognition.Param.(*ColorMatchParam)
		require.True(t, ok)
		require.Equal(t, 5, param.Count)
		require.Nil(t, param.Lower, "flat fields must be ignored when param is present, matching the native parser")
	})

	t.Run("explicit null param still decodes nil", func(t *testing.T) {
		var recognition Recognition
		require.NoError(t, json.Unmarshal([]byte(`{"type":"ColorMatch","param":null}`), &recognition))
		require.Nil(t, recognition.Param)
	})

	t.Run("unknown type keeps the whole object raw", func(t *testing.T) {
		var recognition Recognition
		require.NoError(t, json.Unmarshal([]byte(`{"type":"FutureRecognition","foo":[1]}`), &recognition))
		raw, ok := recognition.Param.(*RawRecognitionParam)
		require.True(t, ok, "unknown types should keep the whole object, got %T", recognition.Param)
		require.JSONEq(t, `{"type":"FutureRecognition","foo":[1]}`, string(*raw))
	})

	t.Run("failure invariance on a bad flat field", func(t *testing.T) {
		recognition := Recognition{Type: RecognitionTypeColorMatch, Param: &ColorMatchParam{Count: 3}}
		before := recognition
		require.Error(t, json.Unmarshal([]byte(`{"type":"ColorMatch","lower":"x"}`), &recognition))
		require.Equal(t, before, recognition)
	})

	t.Run("inline sub-recognition inherits the fallback", func(t *testing.T) {
		var item SubRecognitionItem
		require.NoError(t, json.Unmarshal([]byte(`{"sub_name":"s","recognition":{"type":"ColorMatch","lower":[[1,2,3]]}}`), &item))
		require.NotNil(t, item.Inline)
		param, ok := item.Inline.Recognition.Param.(*ColorMatchParam)
		require.True(t, ok, "sub-recognition should decode flat fields, got %T", item.Inline.Recognition.Param)
		require.Equal(t, [][]int{{1, 2, 3}}, param.Lower)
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

	t.Run("other node fields survive normalization", func(t *testing.T) {
		var node Node
		input := `{"anchor":{"a":"N"},"recognition":{"type":"ColorMatch","lower":[[1,2,3]],"upper":[[9,9,9]]},"next":"self","rate_limit":500,"enabled":false,"attach":{"x":1},"unknown_key":{"deep":[1,2]}}`
		require.NoError(t, json.Unmarshal([]byte(input), &node))
		require.Equal(t, map[string]string{"a": "N"}, node.Anchor)
		require.NotNil(t, node.Recognition)
		require.Equal(t, int64(500), *node.RateLimit)
		require.NotNil(t, node.Enabled)
		require.False(t, *node.Enabled)
		require.Equal(t, map[string]any{"x": float64(1)}, node.Attach)
		require.Equal(t, []NextItem{{Name: "self"}}, node.Next)
	})

	t.Run("failure invariance on a bad next entry", func(t *testing.T) {
		rateLimit := int64(100)
		node := Node{Next: []NextItem{{Name: "keep"}}, RateLimit: &rateLimit}
		require.Error(t, json.Unmarshal([]byte(`{"next":["A",null]}`), &node))
		require.Equal(t, []NextItem{{Name: "keep"}}, node.Next)
		require.Equal(t, int64(100), *node.RateLimit)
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
