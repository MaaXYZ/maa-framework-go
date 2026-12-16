package maa

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRecognitionParams_ROIOffsetOmission(t *testing.T) {
	for name, param := range map[string]any{
		"TemplateMatch": TemplateMatchParam{},
		"FeatureMatch":  FeatureMatchParam{},
		"ColorMatch":    ColorMatchParam{},
		"OCR":           OCRParam{},
		"NNClassify":    NeuralNetworkClassifyParam{},
		"NNDetect":      NeuralNetworkDetectParam{},
		"Custom":        CustomRecognitionParam{},
		"DirectHit":     DirectHitParam{},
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
	t.Run("null template rejected", func(t *testing.T) {
		param := TemplateMatchParam{Template: StringList{"keep.png"}}
		require.Error(t, json.Unmarshal([]byte(`{"template":null}`), &param))
		require.Equal(t, StringList{"keep.png"}, param.Template)
	})
	t.Run("null threshold rejected", func(t *testing.T) {
		param := TemplateMatchParam{Threshold: []float64{0.5}}
		require.Error(t, json.Unmarshal([]byte(`{"threshold":null}`), &param))
		require.Equal(t, []float64{0.5}, param.Threshold)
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
	for _, tc := range []struct {
		name  string
		input string
		want  [2]string
	}{
		{"ordinary pair", `["old","new"]`, [2]string{"old", "new"}},
		{"empty strings", `["",""]`, [2]string{"", ""}},
		{"UTF-8 strings", `["错字","正确🙂"]`, [2]string{"错字", "正确🙂"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var param OCRParam
			require.NoError(t, json.Unmarshal([]byte(`{"replace":`+tc.input+`}`), &param))
			require.Equal(t, [][2]string{tc.want}, param.Replace)

			encoded, err := json.Marshal(param)
			require.NoError(t, err)
			require.JSONEq(t, `{"replace":[`+tc.input+`]}`, string(encoded))
		})
	}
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
		{"numeric pattern", `[7,"new"]`},
		{"numeric replacement", `["old",7]`},
		{"boolean replacement", `["old",false]`},
		{"object replacement", `["old",{}]`},
		{"single string", `"old"`},
		{"single number", `7`},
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
		{"short nested pair pads", `[["old"]]`, [][2]string{{"old", ""}}},
		{"long nested pair truncates", `[["old","new","extra"]]`, [][2]string{{"old", "new"}}},
		{"nested null strings", `[[null,null]]`, [][2]string{{"", ""}}},
		{"nested null pair", `[["old","new"],null]`, [][2]string{{"old", "new"}, {"", ""}}},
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
	for _, threshold := range []string{`null`, `"0.5"`, `true`, `{}`, `[null]`, `[0.5,"bad"]`, `1e400`} {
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
		for _, expected := range []string{`true`, `1.5`, `[[0]]`, `[{}]`, `null`, `2147483648`} {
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

	for _, tc := range []struct {
		name   string
		offset *Rect
		want   Rect
	}{
		{name: "inherit nonzero", want: Rect{1, 2, 3, 4}},
		{name: "clear", offset: &Rect{}, want: Rect{}},
		{name: "inherit zero", want: Rect{}},
		{name: "set nonzero", offset: &Rect{5, 6, 7, 8}, want: Rect{5, 6, 7, 8}},
		{name: "inherit new offset", want: Rect{5, 6, 7, 8}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recognition := RecDirectHit()
			recognition.Param.(*DirectHitParam).ROIOffset = tc.offset
			require.NoError(t, res.OverridePipeline(map[string]*Node{
				name: NewNode(name).SetRecognition(recognition),
			}))
			node, err := res.GetNode(name)
			require.NoError(t, err)
			param := node.Recognition.Param.(*DirectHitParam)
			require.NotNil(t, param.ROIOffset)
			require.Equal(t, tc.want, *param.ROIOffset)
			roi, err := param.ROI.AsRect()
			require.NoError(t, err)
			require.Equal(t, Rect{10, 20, 30, 40}, roi)
		})
	}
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
		`null`, `true`, `false`, `1.5`, `1.0`, `1e2`, `{}`, `{"index":0}`, `  `, ``,
		`[null]`, `[0,true]`, `["Cat",1.5]`, `[[0]]`, `[{}]`, `[0,`,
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
	for _, invalid := range []string{`null`, `true`, `{}`, `1.5`, `1e2`, `  `, ``} {
		require.Error(t, json.Unmarshal([]byte(invalid), &label))
		require.Equal(t, ClassLabel("Cat"), label)
	}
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
		for _, raw := range []string{"", `[]`, `0`, `"Cat"`, `[0,"Mouse"]`} {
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
				var roundTrip Recognition
				require.NoError(t, json.Unmarshal(data, &roundTrip))
				require.Equal(t, expected, neuralExpected(t, &roundTrip))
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
