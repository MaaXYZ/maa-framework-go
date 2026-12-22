package maa

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSubRecognitionItem_UnmarshalJSON(t *testing.T) {
	t.Run("string reference", func(t *testing.T) {
		var item SubRecognitionItem
		require.NoError(t, json.Unmarshal([]byte(`"SomeNodeName"`), &item))
		require.Equal(t, "SomeNodeName", item.NodeName)
		require.Nil(t, item.Inline)
	})

	t.Run("flat inline object", func(t *testing.T) {
		var item SubRecognitionItem
		require.NoError(t, json.Unmarshal([]byte(
			`{"sub_name":"MySub","type":"TemplateMatch","param":{"template":["a.png"],"threshold":[0.8]}}`), &item))
		require.Empty(t, item.NodeName)
		require.NotNil(t, item.Inline)
		require.Equal(t, "MySub", item.Inline.SubName)
		require.Equal(t, RecognitionTypeTemplateMatch, item.Inline.Type)
		require.IsType(t, (*TemplateMatchParam)(nil), item.Inline.Param)
	})

	t.Run("nested recognition envelope", func(t *testing.T) {
		var item SubRecognitionItem
		require.NoError(t, json.Unmarshal([]byte(
			`{"sub_name":"MySub","recognition":{"type":"TemplateMatch","param":{"template":["a.png"]}}}`), &item))
		require.Empty(t, item.NodeName)
		require.NotNil(t, item.Inline)
		require.Equal(t, "MySub", item.Inline.SubName)
		require.Equal(t, RecognitionTypeTemplateMatch, item.Inline.Type)
		param, ok := item.Inline.Param.(*TemplateMatchParam)
		require.True(t, ok)
		require.Equal(t, StringList{"a.png"}, param.Template)
	})

	t.Run("invalid form leaves item unchanged", func(t *testing.T) {
		seeded := SubRecognitionItem{NodeName: "keep"}
		err := json.Unmarshal([]byte(`123`), &seeded)
		require.Error(t, err)
		require.Contains(t, err.Error(), "expected string or object")
		require.Equal(t, SubRecognitionItem{NodeName: "keep"}, seeded)
	})
}

func TestInlineSubRecognition_UnmarshalJSON_FailureLeavesReceiverUnchanged(t *testing.T) {
	seeded := InlineSubRecognition{
		SubName:     "old",
		Recognition: *RecOCR(OCRParam{Threshold: 0.5}),
	}
	before := seeded
	require.Error(t, json.Unmarshal(
		[]byte(`{"sub_name":"new","recognition":{"type":"OCR","param":{"replace":5}}}`), &seeded))
	require.Equal(t, "old", seeded.SubName)
	require.Equal(t, before, seeded)
}

func TestSubRecognitionItem_MarshalJSON(t *testing.T) {
	cases := []struct {
		name string
		item SubRecognitionItem
		want string
	}{
		{"node reference", Ref("OtherNode"), `"OtherNode"`},
		{"inline recognition", Inline(RecDirectHit(), "sub"), `{"sub_name":"sub","recognition":{"type":"DirectHit","param":{}}}`},
		{"zero value", SubRecognitionItem{}, `null`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(tc.item)
			require.NoError(t, err)
			require.JSONEq(t, tc.want, string(data))
		})
	}
}

func TestRecAnd_RecOr_MarshalRoundtrip(t *testing.T) {
	// Build And with mix of ref and inline
	andRec := RecAnd(Ref("NodeRef"), Inline(RecDirectHit(), "sub1")).SetBoxIndex(2)
	b, err := json.Marshal(andRec)
	require.NoError(t, err)
	var reco Recognition
	err = json.Unmarshal(b, &reco)
	require.NoError(t, err)
	require.Equal(t, RecognitionTypeAnd, reco.Type)
	andParam := reco.Param.(*AndRecognitionParam)
	require.Len(t, andParam.AllOf, 2)
	require.Equal(t, 2, andParam.BoxIndex)
	require.Equal(t, "NodeRef", andParam.AllOf[0].NodeName)
	require.Equal(t, "sub1", andParam.AllOf[1].Inline.SubName)

	// Build Or with ref and variadic Inline (no empty sub_name)
	orRec := RecOr(Ref("NodeRef"), Inline(RecTemplateMatch(TemplateMatchParam{Template: []string{"t.png"}})))
	b, err = json.Marshal(orRec)
	require.NoError(t, err)
	err = json.Unmarshal(b, &reco)
	require.NoError(t, err)
	require.Equal(t, RecognitionTypeOr, reco.Type)
	orParam := reco.Param.(*OrRecognitionParam)
	require.Len(t, orParam.AnyOf, 2)
	require.Equal(t, "NodeRef", orParam.AnyOf[0].NodeName)
	require.Nil(t, orParam.AnyOf[0].Inline)
	require.NotNil(t, orParam.AnyOf[1].Inline)
	require.Equal(t, RecognitionTypeTemplateMatch, orParam.AnyOf[1].Inline.Type)
}

func TestAndRecognitionParam_UnmarshalJSON(t *testing.T) {
	const nodeName = "CreditShoppingBuyFirst"

	const pipelineJSON = `
{
    "CreditShoppingBuyFirst": {
        "doc": "优先购买",
        "recognition": "And",
        "box_index": 3,
        "all_of": [
            {
                "sub_name": "CreditIcon",
                "recognition": "TemplateMatch",
                "template": "CreditShopping/CreditIcon.png",
                "roi": [
                    74,
                    103,
                    1131,
                    538
                ],
                "order_by": "vertical"
            },
            {
                "doc": "非售罄",
                "sub_name": "NotSoldOut",
                "recognition": "ColorMatch",
                "method": 6,
                "roi": "CreditIcon",
                "roi_offset": [
                    -95,
                    -145,
                    150,
                    200
                ],
                "lower": [
                    120
                ],
                "upper": [
                    255
                ],
                "count": 20000
            },
            {
                "doc": "按用户指定顺序购买",
                "sub_name": "BuyFirstOCR",
                "recognition": "OCR",
                "roi": "NotSoldOut",
                "roi_offset": [
                    0,
                    170,
                    0,
                    -160
                ],
                "expected": "^(嵌晶玉|武库配额)$",
                "order_by": "Expected"
            },
            {
                "doc": "买得起（价格不是红色）",
                "sub_name": "Affordable",
                "recognition": "ColorMatch",
                "roi": "BuyFirstOCR",
                "roi_offset": [
                    65,
                    -40,
                    -20,
                    1
                ],
                "lower": [
                    76,
                    76,
                    76
                ],
                "upper": [
                    108,
                    108,
                    108
                ],
                "count": 20,
                "order_by": "vertical"
            }
        ],
        "next": [
            "CreditShoppingBuyFirstItem"
        ]
    }
}
`

	resource := createResource(t)
	defer resource.Destroy()

	// Setup test pipeline
	err := resource.overridePipeline(pipelineJSON)
	require.NoError(t, err, "should successfully set pipeline")

	// Get node JSON
	nodeJSON, err := resource.GetNodeJSON(nodeName)
	require.NoError(t, err, "should successfully get node JSON")
	require.NotEmpty(t, nodeJSON, "node JSON should not be empty")

	// Unmarshal node
	var parsedNode Node
	err = json.Unmarshal([]byte(nodeJSON), &parsedNode)
	require.NoError(t, err, "should successfully unmarshal node")

	// Verify recognition configuration
	require.NotNil(t, parsedNode.Recognition, "recognition should not be nil")
	require.Equal(t, RecognitionTypeAnd, parsedNode.Recognition.Type, "recognition type should be And")

	// Verify And recognition parameters
	andParam, ok := parsedNode.Recognition.Param.(*AndRecognitionParam)
	require.True(t, ok, "param should be of type *AndRecognitionParam")
	require.NotNil(t, andParam, "And recognition param should not be nil")
	require.Equal(t, 3, andParam.BoxIndex, "box_index should be 3")
	require.Len(t, andParam.AllOf, 4, "all_of should contain 4 sub-recognition items")

	// Verify first sub-recognition item (TemplateMatch) — inline object from GetNodeData
	templateMatchItem := andParam.AllOf[0].Inline
	require.NotNil(t, templateMatchItem, "first sub-item should not be nil")
	require.Equal(t, "CreditIcon", templateMatchItem.SubName, "first sub-item name should be CreditIcon")
	require.Equal(t, RecognitionTypeTemplateMatch, templateMatchItem.Type, "first sub-item type should be TemplateMatch")
	templateParam, ok := templateMatchItem.Param.(*TemplateMatchParam)
	require.True(t, ok, "first sub-item param should be of type *TemplateMatchParam")
	require.NotEmpty(t, templateParam.Template, "template path should not be empty")
	require.Equal(t, TemplateMatchOrderByVertical, templateParam.OrderBy, "order_by should be Vertical")

	// Verify second sub-recognition item (ColorMatch)
	colorMatchItem := andParam.AllOf[1].Inline
	require.NotNil(t, colorMatchItem, "second sub-item should not be nil")
	require.Equal(t, "NotSoldOut", colorMatchItem.SubName, "second sub-item name should be NotSoldOut")
	require.Equal(t, RecognitionTypeColorMatch, colorMatchItem.Type, "second sub-item type should be ColorMatch")
	colorParam, ok := colorMatchItem.Param.(*ColorMatchParam)
	require.True(t, ok, "second sub-item param should be of type *ColorMatchParam")
	require.Equal(t, ColorMatchMethodGRAY, colorParam.Method, "color match method should be GRAY")
	require.Equal(t, 20000, colorParam.Count, "pixel count threshold should be 20000")

	// Verify third sub-recognition item (OCR)
	ocrItem := andParam.AllOf[2].Inline
	require.NotNil(t, ocrItem, "third sub-item should not be nil")
	require.Equal(t, "BuyFirstOCR", ocrItem.SubName, "third sub-item name should be BuyFirstOCR")
	require.Equal(t, RecognitionTypeOCR, ocrItem.Type, "third sub-item type should be OCR")
	ocrParam, ok := ocrItem.Param.(*OCRParam)
	require.True(t, ok, "third sub-item param should be of type *OCRParam")
	require.NotEmpty(t, ocrParam.Expected, "OCR expected text should not be empty")

	// Verify fourth sub-recognition item (ColorMatch)
	affordableItem := andParam.AllOf[3].Inline
	require.NotNil(t, affordableItem, "fourth sub-item should not be nil")
	require.Equal(t, "Affordable", affordableItem.SubName, "fourth sub-item name should be Affordable")
	require.Equal(t, RecognitionTypeColorMatch, affordableItem.Type, "fourth sub-item type should be ColorMatch")
	affordableParam, ok := affordableItem.Param.(*ColorMatchParam)
	require.True(t, ok, "fourth sub-item param should be of type *ColorMatchParam")
	require.Equal(t, 20, affordableParam.Count, "pixel count threshold should be 20")
	require.Equal(t, ColorMatchOrderByVertical, affordableParam.OrderBy, "order_by should be Vertical")
}

func TestRecognitionParams_ROIOffsetOmission(t *testing.T) {
	for name, param := range map[string]any{
		"TemplateMatch": TemplateMatchParam{},
		"FeatureMatch":  FeatureMatchParam{},
		"ColorMatch":    ColorMatchParam{},
		"OCR":           OCRParam{},
		"NNClassify":    NeuralNetworkClassifyParam{},
		"NNDetect":      NeuralNetworkDetectParam{},
		"Custom":        CustomRecognitionParam{},
	} {
		t.Run(name+" zero offset omitted", func(t *testing.T) {
			data, err := json.Marshal(param)
			require.NoError(t, err)
			require.NotContains(t, string(data), "roi_offset",
				"zero roi_offset must encode as absent so parent-node inheritance applies, got %s", data)
		})
	}
	t.Run("nonzero offset encoded", func(t *testing.T) {
		data, err := json.Marshal(TemplateMatchParam{ROIOffset: Rect{1, 2, 3, 4}})
		require.NoError(t, err)
		require.Contains(t, string(data), `"roi_offset":[1,2,3,4]`)
	})
}

func TestTemplateMatchParam_TemplateThresholdJSON(t *testing.T) {
	t.Run("scalar template normalizes", func(t *testing.T) {
		var param TemplateMatchParam
		require.NoError(t, json.Unmarshal([]byte(`{"template":"a.png"}`), &param))
		require.Equal(t, StringList{"a.png"}, param.Template)
	})
	t.Run("scalar threshold normalizes", func(t *testing.T) {
		var param TemplateMatchParam
		require.NoError(t, json.Unmarshal([]byte(`{"threshold":0.7}`), &param))
		require.Equal(t, []float64{0.7}, param.Threshold)
	})
	t.Run("nil lists omitted to inherit", func(t *testing.T) {
		data, err := json.Marshal(TemplateMatchParam{})
		require.NoError(t, err)
		require.JSONEq(t, `{}`, string(data))
	})
	t.Run("empty non-nil lists encode as clear", func(t *testing.T) {
		data, err := json.Marshal(TemplateMatchParam{Template: StringList{}, Threshold: []float64{}})
		require.NoError(t, err)
		require.JSONEq(t, `{"template":[],"threshold":[]}`, string(data))
	})
	t.Run("feature match scalar template", func(t *testing.T) {
		var param FeatureMatchParam
		require.NoError(t, json.Unmarshal([]byte(`{"template":"a.png"}`), &param))
		require.Equal(t, StringList{"a.png"}, param.Template)
	})
	t.Run("failure invariance keeps all fields", func(t *testing.T) {
		seeded := TemplateMatchParam{
			ROI:       NewTargetString("NodeA"),
			ROIOffset: Rect{1, 2, 3, 4},
			Template:  StringList{"old.png"},
			Threshold: []float64{0.7},
			OrderBy:   TemplateMatchOrderByScore,
			Index:     2,
			Method:    TemplateMatchMethodCCORR_NORMED,
			GreenMask: true,
		}
		before := seeded
		require.Error(t, json.Unmarshal([]byte(`{"template":null}`), &seeded))
		require.Equal(t, before, seeded)
		require.Error(t, json.Unmarshal([]byte(`{"threshold":null}`), &seeded))
		require.Equal(t, before, seeded)
	})
}

func TestOCRParam_EngineAndConditionWire(t *testing.T) {
	const data = `{"engine":"WeChatOCR","condition":"$1 < $2","threshold":0}`
	var param OCRParam
	require.NoError(t, json.Unmarshal([]byte(data), &param))
	require.Equal(t, OCREngineWeChatOCR, param.Engine)
	require.Equal(t, "$1 < $2", *param.Condition)
	encoded, err := json.Marshal(RecOCR(param).Param)
	require.NoError(t, err)
	require.JSONEq(t, data, string(encoded))

	// An explicit empty condition overrides the seeded value instead of
	// being dropped as absent.
	require.NoError(t, json.Unmarshal([]byte(`{"condition":""}`), &param))
	encoded, err = json.Marshal(param)
	require.NoError(t, err)
	require.JSONEq(t, `{"engine":"WeChatOCR","condition":"","threshold":0}`, string(encoded))
}

func TestOCRReplaceShorthand_NormalizesValidPair(t *testing.T) {
	var param OCRParam
	require.NoError(t, json.Unmarshal([]byte(`{"replace":["old","new"]}`), &param))
	require.Equal(t, [][2]string{{"old", "new"}}, param.Replace)

	encoded, err := json.Marshal(param)
	require.NoError(t, err)
	require.JSONEq(t, `{"replace":[["old","new"]]}`, string(encoded))
}

func TestOCRReplaceShorthand_RejectsInvalidPairWithoutMutation(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
	}{
		{"one element", `["old"]`},
		{"three elements", `["old","new","extra"]`},
		{"null pattern", `[null,"new"]`},
		{"null replacement", `["old",null]`},
		{"numeric replacement", `["old",7]`},
		{"single string", `"old"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expected := StringList{"keep"}
			replace := [][2]string{{"old", "fixed"}}
			param := OCRParam{
				ROI: NewTargetString("NodeA"), ROIOffset: Rect{1, 2, 3, 4}, Expected: expected,
				Threshold: 0.7, Replace: replace, OrderBy: OCROrderByExpected,
				Index: 2, OnlyRec: true, Model: "custom", ColorFilter: "ColorNode",
			}
			input := fmt.Sprintf(`{"roi":true,"roi_offset":[9,10],"expected":"new","threshold":0.2,"model":"new","replace":%s}`, tc.input)
			require.Error(t, json.Unmarshal([]byte(input), &param))
			require.Equal(t, OCRParam{
				ROI: NewTargetString("NodeA"), ROIOffset: Rect{1, 2, 3, 4}, Expected: StringList{"keep"},
				Threshold: 0.7, Replace: [][2]string{{"old", "fixed"}}, OrderBy: OCROrderByExpected,
				Index: 2, OnlyRec: true, Model: "custom", ColorFilter: "ColorNode",
			}, param)
			require.Equal(t, StringList{"keep"}, expected)
			require.Equal(t, [][2]string{{"old", "fixed"}}, replace)
		})
	}
}

func TestOCRReplaceShorthand_PreservesListDecoding(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
		want  [][2]string
	}{
		{"empty list", `[]`, [][2]string{}},
		{"null list", `null`, nil},
		{"nested pair", `[["old","new"]]`, [][2]string{{"old", "new"}}},
		{"multiple nested pairs", `[["a","b"],["c","d"]]`, [][2]string{{"a", "b"}, {"c", "d"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			param := OCRParam{Replace: [][2]string{{"keep", "fixed"}}, Model: "custom"}
			require.NoError(t, json.Unmarshal([]byte(`{"replace":`+tc.input+`}`), &param))
			require.Equal(t, tc.want, param.Replace)
			require.Equal(t, "custom", param.Model)
		})
	}
}

func TestNeuralNetworkDetectParam_ThresholdJSON(t *testing.T) {
	for _, tc := range []struct {
		name      string
		field     string
		want      []float64
		canonical string
	}{
		{name: "missing"},
		{name: "scalar", field: `,"threshold":0.5`, want: []float64{0.5}, canonical: `[0.5]`},
		{name: "scalar zero", field: `,"threshold":0`, want: []float64{0}, canonical: `[0]`},
		{name: "array", field: `,"threshold":[0.5,0]`, want: []float64{0.5, 0}, canonical: `[0.5,0]`},
		{name: "empty array", field: `,"threshold":[]`, want: []float64{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := `{"type":"NeuralNetworkDetect","param":{"model":"detector.onnx"` + tc.field + `}}`
			var recognition Recognition
			require.NoError(t, json.Unmarshal([]byte(input), &recognition))
			param := recognition.Param.(*NeuralNetworkDetectParam)
			require.Equal(t, tc.want, param.Threshold)

			encoded, err := json.Marshal(recognition)
			require.NoError(t, err)
			var wire struct {
				Param struct {
					Threshold json.RawMessage `json:"threshold"`
				} `json:"param"`
			}
			require.NoError(t, json.Unmarshal(encoded, &wire))
			if tc.canonical == "" {
				require.Nil(t, wire.Param.Threshold, "empty thresholds should inherit")
			} else {
				require.JSONEq(t, tc.canonical, string(wire.Param.Threshold))
			}
		})
	}
}

func TestNeuralNetworkDetectParam_AllFieldsRoundTrip(t *testing.T) {
	const input = `{"roi":[1,2,30,40],"roi_offset":[5,6,7,8],"labels":["cat","dog"],"model":"detector.onnx","expected":[0,"dog"],"threshold":0.5,"order_by":"Score","index":1}`
	var param NeuralNetworkDetectParam
	require.NoError(t, json.Unmarshal([]byte(input), &param))
	require.Equal(t, NeuralNetworkDetectParam{
		ROI:       NewTargetRect(Rect{1, 2, 30, 40}),
		ROIOffset: Rect{5, 6, 7, 8},
		Labels:    []string{"cat", "dog"},
		Model:     "detector.onnx",
		Expected:  ClassSelectors{ClassIndex(0), ClassLabel("dog")},
		Threshold: []float64{0.5},
		OrderBy:   NeuralNetworkDetectOrderByScore,
		Index:     1,
	}, param)

	encoded, err := json.Marshal(param)
	require.NoError(t, err)
	require.JSONEq(t, `{"roi":[1,2,30,40],"roi_offset":[5,6,7,8],"labels":["cat","dog"],"model":"detector.onnx","expected":[0,"dog"],"threshold":[0.5],"order_by":"Score","index":1}`, string(encoded))
}

func TestNeuralNetworkDetectParam_DestinationReuse(t *testing.T) {
	param := NeuralNetworkDetectParam{
		Model:     "detector.onnx",
		Labels:    []string{"cat"},
		Expected:  ClassSelectors{ClassLabel("cat")},
		Threshold: []float64{0.25},
	}
	require.NoError(t, json.Unmarshal([]byte(`{"index":1}`), &param))
	require.Equal(t, "detector.onnx", param.Model)
	require.Equal(t, StringList{"cat"}, param.Labels)
	require.Equal(t, ClassSelectors{ClassLabel("cat")}, param.Expected)
	require.Equal(t, []float64{0.25}, param.Threshold)
	require.Equal(t, 1, param.Index)

	require.NoError(t, json.Unmarshal([]byte(`{"threshold":0.5}`), &param))
	require.Equal(t, "detector.onnx", param.Model)
	require.Equal(t, []float64{0.5}, param.Threshold)
	before := param
	require.NoError(t, json.Unmarshal([]byte(`null`), &param))
	require.Equal(t, before, param)
}

func TestNeuralNetworkDetectParam_InvalidPreservesValue(t *testing.T) {
	for _, threshold := range []string{`null`, `[null]`, `"0.5"`, `[0.5,"bad"]`, `1e400`} {
		t.Run(threshold, func(t *testing.T) {
			labels := []string{"old"}
			expected := ClassSelectors{ClassLabel("old")}
			thresholds := []float64{0.25}
			param := NeuralNetworkDetectParam{
				ROI:       NewTargetRect(Rect{1, 2, 3, 4}),
				ROIOffset: Rect{5, 6, 7, 8},
				Labels:    labels,
				Model:     "old.onnx",
				Expected:  expected,
				Threshold: thresholds,
				OrderBy:   NeuralNetworkDetectOrderByScore,
				Index:     1,
			}
			before := param
			input := `{"labels":["new"],"model":"new.onnx","expected":[0],"threshold":` + threshold + `}`
			require.Error(t, json.Unmarshal([]byte(input), &param))
			require.Equal(t, before, param)
			require.Equal(t, []string{"old"}, labels)
			require.Equal(t, ClassSelectors{ClassLabel("old")}, expected)
			require.Equal(t, []float64{0.25}, thresholds)
		})
	}

	t.Run("invalid labels do not mutate their backing array", func(t *testing.T) {
		labels := []string{"old", "second"}
		param := NeuralNetworkDetectParam{Labels: labels, Model: "old.onnx", Threshold: []float64{0.25}}
		before := param
		require.Error(t, json.Unmarshal([]byte(`{"labels":["new",1],"threshold":0.5}`), &param))
		require.Equal(t, before, param)
		require.Equal(t, []string{"old", "second"}, labels)
	})

	t.Run("invalid expected preserves every field", func(t *testing.T) {
		param := NeuralNetworkDetectParam{
			ROI:       NewTargetRect(Rect{1, 2, 3, 4}),
			ROIOffset: Rect{5, 6, 7, 8},
			Labels:    StringList{"cat"},
			Model:     "old.onnx",
			Expected:  ClassSelectors{ClassLabel("old")},
			Threshold: []float64{0.25},
			OrderBy:   NeuralNetworkDetectOrderByScore,
			Index:     1,
		}
		before := param
		for _, expected := range []string{`null`, `2147483648`} {
			require.Error(t, json.Unmarshal([]byte(`{"labels":["new"],"model":"new.onnx","expected":`+expected+`,"threshold":0.5}`), &param))
			require.Equal(t, before, param)
		}
	})
}

func TestNeuralNetworkDetectParam_NativeScalarThreshold(t *testing.T) {
	res := createResource(t)
	t.Cleanup(func() { require.NoError(t, res.Destroy()) })
	var recognition Recognition
	require.NoError(t, json.Unmarshal([]byte(`{"type":"NeuralNetworkDetect","param":{"model":"detector.onnx","threshold":0.5}}`), &recognition))
	require.NoError(t, res.OverridePipeline(map[string]*Node{
		"DetectThreshold": NewNode("DetectThreshold").SetRecognition(&recognition),
	}))
	node, err := res.GetNode("DetectThreshold")
	require.NoError(t, err)
	require.Equal(t, []float64{0.5}, node.Recognition.Param.(*NeuralNetworkDetectParam).Threshold)
}

func TestDirectHitParam_ROIOffsetJSON(t *testing.T) {
	for _, tc := range []struct {
		name   string
		offset *Rect
		json   string
	}{
		{name: "unspecified", json: `{}`},
		{name: "explicit zero", offset: &Rect{}, json: `{"roi_offset":[0,0,0,0]}`},
		{name: "nonzero", offset: &Rect{1, 2, 3, 4}, json: `{"roi_offset":[1,2,3,4]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			encoded, err := json.Marshal(DirectHitParam{ROIOffset: tc.offset})
			require.NoError(t, err)
			require.JSONEq(t, tc.json, string(encoded))

			var decoded DirectHitParam
			require.NoError(t, json.Unmarshal([]byte(tc.json), &decoded))
			require.Equal(t, tc.offset, decoded.ROIOffset)
		})
	}
}

func TestDirectHitParam_NativeROIOffsetInheritance(t *testing.T) {
	res := createResource(t)
	t.Cleanup(func() { require.NoError(t, res.Destroy()) })

	const name = "DirectHitOffset"
	const initial = `{"DirectHitOffset":{"recognition":{"type":"DirectHit","param":{"roi":[10,20,30,40],"roi_offset":[1,2,3,4]}}}}`
	require.NoError(t, res.OverridePipeline(initial))

	runTrinaryInheritance(t, []trinaryStep[Rect]{
		{name: "inherit nonzero", want: Rect{1, 2, 3, 4}},
		{name: "clear", value: &Rect{}, want: Rect{}},
		{name: "inherit zero", want: Rect{}},
		{name: "set nonzero", value: &Rect{5, 6, 7, 8}, want: Rect{5, 6, 7, 8}},
		{name: "inherit new offset", want: Rect{5, 6, 7, 8}},
	}, func(offset *Rect) {
		recognition := RecDirectHit()
		recognition.Param.(*DirectHitParam).ROIOffset = offset
		require.NoError(t, res.OverridePipeline(map[string]*Node{
			name: NewNode(name).SetRecognition(recognition),
		}))
	}, func(t *testing.T) Rect {
		node, err := res.GetNode(name)
		require.NoError(t, err)
		param := node.Recognition.Param.(*DirectHitParam)
		require.NotNil(t, param.ROIOffset)
		roi, err := param.ROI.AsRect()
		require.NoError(t, err)
		require.Equal(t, Rect{10, 20, 30, 40}, roi)
		return *param.ROIOffset
	})
}

func TestClassSelectors_JSON(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  ClassSelectors
		json  string
	}{
		{`0`, ClassSelectors{ClassIndex(0)}, `[0]`},
		{`-1`, ClassSelectors{ClassIndex(-1)}, `[-1]`},
		{`"Cat"`, ClassSelectors{ClassLabel("Cat")}, `["Cat"]`},
		{`""`, ClassSelectors{ClassLabel("")}, `[""]`},
		{`"0"`, ClassSelectors{ClassLabel("0")}, `["0"]`},
		{`[0,2]`, ClassSelectors{ClassIndex(0), ClassIndex(2)}, `[0,2]`},
		{`["猫","Mouse"]`, ClassSelectors{ClassLabel("猫"), ClassLabel("Mouse")}, `["猫","Mouse"]`},
		{` [0,"Mouse",0] `, ClassSelectors{ClassIndex(0), ClassLabel("Mouse"), ClassIndex(0)}, `[0,"Mouse",0]`},
		{`[]`, ClassSelectors{}, `[]`},
	} {
		t.Run(tc.input, func(t *testing.T) {
			var got ClassSelectors
			require.NoError(t, json.Unmarshal([]byte(tc.input), &got))
			require.Equal(t, tc.want, got)
			data, err := json.Marshal(got)
			require.NoError(t, err)
			require.JSONEq(t, tc.json, string(data))
		})
	}
}

func TestClassSelectors_RejectInvalidJSON(t *testing.T) {
	for _, input := range []string{
		`null`, `true`, `1.5`, `{}`, ``, `[null]`, `[0,true]`, `[[0]]`, `[0,`,
		`999999999999999999999999999999999`,
	} {
		t.Run(input, func(t *testing.T) {
			got := ClassSelectors{ClassLabel("original")}
			require.Error(t, json.Unmarshal([]byte(input), &got))
			require.Equal(t, ClassSelectors{ClassLabel("original")}, got)
		})
	}
}

func TestClassSelector_Accessors(t *testing.T) {
	var zero ClassSelector
	for _, selector := range []ClassSelector{zero, ClassIndex(2)} {
		require.True(t, selector.IsIndex())
		require.False(t, selector.IsLabel())
		index, err := selector.AsIndex()
		require.NoError(t, err)
		require.Equal(t, selector, ClassIndex(index))
		_, err = selector.AsLabel()
		require.Error(t, err)
	}
	label := ClassLabel("Cat")
	require.True(t, label.IsLabel())
	require.False(t, label.IsIndex())
	got, err := label.AsLabel()
	require.NoError(t, err)
	require.Equal(t, "Cat", got)
	_, err = label.AsIndex()
	require.Error(t, err)
	// A failed decode must not replace a previously valid value.
	require.Error(t, json.Unmarshal([]byte(`null`), &label))
	require.Equal(t, ClassLabel("Cat"), label)
	require.NoError(t, json.Unmarshal([]byte(`2`), &label))
	require.Equal(t, ClassIndex(2), label)
	require.NoError(t, json.Unmarshal([]byte(`"Dog"`), &label))
	require.Equal(t, ClassLabel("Dog"), label)
}

func TestClassSelector_IndexInt32Range(t *testing.T) {
	// The pipeline parser deserializes indexes into a C++ int, so indexes
	// beyond int32 fail the node load upstream in both directions.
	for _, index := range []int{math.MinInt32, -1, 0, math.MaxInt32} {
		data, err := json.Marshal(ClassIndex(index))
		require.NoError(t, err)
		var selector ClassSelector
		require.NoError(t, json.Unmarshal(data, &selector))
		got, err := selector.AsIndex()
		require.NoError(t, err)
		require.Equal(t, index, got)
	}
	for _, input := range []string{`2147483648`, `-2147483649`, `[2147483648]`, `["Cat",-2147483649]`} {
		t.Run(input, func(t *testing.T) {
			selectors := ClassSelectors{ClassLabel("original")}
			require.Error(t, json.Unmarshal([]byte(input), &selectors))
			require.Equal(t, ClassSelectors{ClassLabel("original")}, selectors)
		})
	}
	if math.MaxInt > math.MaxInt32 {
		// Wider-than-int32 indexes only exist where int itself is wider.
		outOfRange := math.MaxInt32
		outOfRange++
		_, err := json.Marshal(ClassIndex(outOfRange))
		require.Error(t, err)
	}
}

func neuralExpected(t *testing.T, rec *Recognition) ClassSelectors {
	t.Helper()
	switch p := rec.Param.(type) {
	case *NeuralNetworkClassifyParam:
		return p.Expected
	case *NeuralNetworkDetectParam:
		return p.Expected
	default:
		t.Fatalf("unexpected recognition parameter type %T", rec.Param)
		return nil
	}
}

func neuralRecognition(tp RecognitionType, expected ClassSelectors) *Recognition {
	if tp == RecognitionTypeNeuralNetworkClassify {
		return RecNeuralNetworkClassify(NeuralNetworkClassifyParam{Model: "model.onnx", Expected: expected})
	}
	return RecNeuralNetworkDetect(NeuralNetworkDetectParam{Model: "model.onnx", Expected: expected})
}

func TestNeuralNetworkExpected_JSON(t *testing.T) {
	for _, tp := range []RecognitionType{RecognitionTypeNeuralNetworkClassify, RecognitionTypeNeuralNetworkDetect} {
		for _, raw := range []string{"", `[]`, `0`, `[0,"Mouse"]`} {
			t.Run(string(tp)+"/"+raw, func(t *testing.T) {
				param := `"model":"model.onnx"`
				if raw != "" {
					param += `,"expected":` + raw
				}
				var rec Recognition
				require.NoError(t, json.Unmarshal([]byte(fmt.Sprintf(`{"type":%q,"param":{%s}}`, tp, param)), &rec))
				expected := neuralExpected(t, &rec)
				if raw == "" {
					require.Nil(t, expected)
				} else {
					require.NotNil(t, expected)
				}
				data, err := json.Marshal(rec)
				require.NoError(t, err)
				var output struct {
					Param map[string]json.RawMessage `json:"param"`
				}
				require.NoError(t, json.Unmarshal(data, &output))
				if raw == "" {
					require.NotContains(t, output.Param, "expected")
				} else {
					want, err := json.Marshal(expected)
					require.NoError(t, err)
					require.JSONEq(t, string(want), string(output.Param["expected"]))
				}
			})
		}
	}
}

func TestNeuralNetworkExpected_ConstructorCopiesList(t *testing.T) {
	for _, tp := range []RecognitionType{RecognitionTypeNeuralNetworkClassify, RecognitionTypeNeuralNetworkDetect} {
		t.Run(string(tp), func(t *testing.T) {
			input := ClassSelectors{ClassIndex(0), ClassLabel("Mouse")}
			rec := neuralRecognition(tp, input)
			input[0] = ClassIndex(2)
			require.Equal(t, ClassSelectors{ClassIndex(0), ClassLabel("Mouse")}, neuralExpected(t, rec))
			require.Nil(t, neuralExpected(t, neuralRecognition(tp, nil)))
			require.Equal(t, ClassSelectors{}, neuralExpected(t, neuralRecognition(tp, ClassSelectors{})))
		})
	}
}

func TestResource_OverridePipeline_NeuralNetworkExpected(t *testing.T) {
	for _, tp := range []RecognitionType{RecognitionTypeNeuralNetworkClassify, RecognitionTypeNeuralNetworkDetect} {
		t.Run(string(tp), func(t *testing.T) {
			res := createResource(t)
			t.Cleanup(func() { require.NoError(t, res.Destroy()) })
			mixed := ClassSelectors{ClassIndex(0), ClassLabel("Mouse")}
			for _, step := range []struct {
				name        string
				input, want ClassSelectors
			}{
				{"set mixed", mixed, mixed},
				{"inherit", nil, mixed},
				{"clear", ClassSelectors{}, ClassSelectors{}},
			} {
				require.NoError(t, res.OverridePipeline(map[string]*Node{
					"Expected": {Recognition: neuralRecognition(tp, step.input)},
				}), step.name)
				node, err := res.GetNode("Expected")
				require.NoError(t, err, step.name)
				require.NotNil(t, node.Recognition)
				require.Equal(t, step.want, neuralExpected(t, node.Recognition), step.name)
			}
		})
	}
}

func TestClassSelectors_UsesConfiguredJSONCodec(t *testing.T) {
	resetJSONCodecForTest(t)
	encoded, decoded := false, false
	SetJSONEncoder(func(v any) ([]byte, error) {
		encoded = true
		return json.Marshal(v)
	})
	SetJSONDecoder(func(data []byte, v any) error {
		decoded = true
		return json.Unmarshal(data, v)
	})
	var selectors ClassSelectors
	require.NoError(t, json.Unmarshal([]byte(`[0,"Mouse"]`), &selectors))
	require.True(t, decoded)
	data, err := json.Marshal(selectors)
	require.NoError(t, err)
	require.True(t, encoded)
	require.JSONEq(t, `[0,"Mouse"]`, string(data))
}
