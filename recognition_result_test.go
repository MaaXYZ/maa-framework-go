package maa

import (
	"bytes"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

type recognitionDetailRawList []map[string]any

func (l *recognitionDetailRawList) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*l = nil
		return nil
	}
	switch trimmed[0] {
	case '[':
		var items []map[string]any
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return err
		}
		*l = items
		return nil
	case '{':
		var item map[string]any
		if err := json.Unmarshal(trimmed, &item); err != nil {
			return err
		}
		*l = []map[string]any{item}
		return nil
	default:
		return fmt.Errorf("invalid recognition detail list: %s", string(trimmed))
	}
}

type recognitionDetailRaw struct {
	All      recognitionDetailRawList `json:"all"`
	Best     map[string]any           `json:"best"`
	Filtered recognitionDetailRawList `json:"filtered"`
}

type testRecognitionDetailCustomRec struct{}

func (t *testRecognitionDetailCustomRec) Run(_ *Context, _ *CustomRecognitionArg) (*CustomRecognitionResult, bool) {
	return &CustomRecognitionResult{
		Box:    Rect{10, 20, 30, 40},
		Detail: "custom-recognition-detail",
	}, true
}

type recognitionDetailTestCase struct {
	name  string
	typ   RecognitionType
	param RecognitionParam
}

func recognitionDetailTestCases() []recognitionDetailTestCase {
	return []recognitionDetailTestCase{
		{
			name:  "direct_hit",
			typ:   RecognitionTypeDirectHit,
			param: &DirectHitParam{},
		},
		{
			name: "template_match",
			typ:  RecognitionTypeTemplateMatch,
			param: &TemplateMatchParam{
				Template:  []string{"Wilderness/EnterWilderness.png"},
				Threshold: []float64{0.01},
				OrderBy:   TemplateMatchOrderByScore,
			},
		},
		{
			name: "feature_match",
			typ:  RecognitionTypeFeatureMatch,
			param: &FeatureMatchParam{
				Template: []string{"Wilderness/CollectTrust.png"},
				Count:    1,
				Detector: FeatureMatchMethodORB,
				Ratio:    1.0,
			},
		},
		{
			name: "color_match",
			typ:  RecognitionTypeColorMatch,
			param: &ColorMatchParam{
				Method:    ColorMatchMethodRGB,
				Lower:     [][]int{{0, 0, 0}},
				Upper:     [][]int{{255, 255, 255}},
				Count:     1,
				Connected: true,
			},
		},
		{
			name: "ocr",
			typ:  RecognitionTypeOCR,
			param: &OCRParam{
				Expected:  []string{".*"},
				Threshold: 0.0,
				OrderBy:   OCROrderByLength,
			},
		},
		{
			name: "and",
			typ:  RecognitionTypeAnd,
			param: &AndRecognitionParam{
				AllOf: []SubRecognitionItem{
					Inline(RecTemplateMatch(TemplateMatchParam{
						Template:  []string{"Wilderness/EnterWilderness.png"},
						Threshold: []float64{0.01},
						OrderBy:   TemplateMatchOrderByScore,
					}), "template"),
					Inline(RecColorMatch(ColorMatchParam{
						Lower:     [][]int{{0, 0, 0}},
						Upper:     [][]int{{255, 255, 255}},
						Count:     1,
						Connected: true,
					}), "color"),
				},
				BoxIndex: 0,
			},
		},
		{
			name: "or",
			typ:  RecognitionTypeOr,
			param: &OrRecognitionParam{
				AnyOf: []SubRecognitionItem{
					Inline(RecTemplateMatch(TemplateMatchParam{
						Template:  []string{"Wilderness/EnterWilderness.png"},
						Threshold: []float64{0.01},
						OrderBy:   TemplateMatchOrderByScore,
					})),
					Inline(RecColorMatch(ColorMatchParam{
						Lower:     [][]int{{0, 0, 0}},
						Upper:     [][]int{{255, 255, 255}},
						Count:     1,
						Connected: true,
					})),
				},
			},
		},
		{
			name: "nn_classify",
			typ:  RecognitionTypeNeuralNetworkClassify,
			param: &NeuralNetworkClassifyParam{
				Labels:   []string{"cat", "dog", "mouse"},
				Model:    "classify/classifier.onnx",
				Expected: ClassSelectors{ClassIndex(0), ClassIndex(2)},
				OrderBy:  NeuralNetworkClassifyOrderByScore,
				Index:    0,
			},
		},
		{
			name: "nn_detect",
			typ:  RecognitionTypeNeuralNetworkDetect,
			param: &NeuralNetworkDetectParam{
				Model:    "ocr/det.onnx",
				Expected: ClassSelectors{ClassIndex(0)},
				OrderBy:  NeuralNetworkDetectOrderByArea,
				Index:    0,
			},
		},
		{
			name: "custom",
			typ:  RecognitionTypeCustom,
			param: &CustomRecognitionParam{
				CustomRecognition:      "TestRecognitionDetail_Custom",
				CustomRecognitionParam: map[string]any{"key": "value"},
			},
		},
	}
}

type testRecognitionDetailFromRecognitionAct struct {
	results chan testRecognitionDetailResult
}

type testRecognitionDetailResult struct {
	imageErr       error
	imageAvailable bool
	cases          []testRecognitionCaseResult
}

type testRecognitionCaseResult struct {
	name   string
	typ    RecognitionType
	detail *RecognitionDetail
	err    error
	assert func(*testing.T, *RecognitionDetail)
}

func (a *testRecognitionDetailFromRecognitionAct) Run(ctx *Context, _ *CustomActionArg) bool {
	img, err := ctx.GetTasker().GetController().CacheImage()
	results := testRecognitionDetailResult{imageErr: err, imageAvailable: img != nil}
	if err != nil || img == nil {
		a.results <- results
		return true
	}

	assertions := map[string]func(t *testing.T, detail *RecognitionDetail){
		"direct_hit": func(t *testing.T, detail *RecognitionDetail) {
			require.Nil(t, detail.Results)
		},
		"template_match": func(t *testing.T, detail *RecognitionDetail) {
			if len(detail.Results.All) == 0 {
				return
			}
			val, ok := detail.Results.All[0].AsTemplateMatch()
			require.True(t, ok)
			require.NotNil(t, val)
		},
		"feature_match": func(t *testing.T, detail *RecognitionDetail) {
			if len(detail.Results.All) == 0 {
				return
			}
			val, ok := detail.Results.All[0].AsFeatureMatch()
			require.True(t, ok)
			require.NotNil(t, val)
		},
		"color_match": func(t *testing.T, detail *RecognitionDetail) {
			if len(detail.Results.All) == 0 {
				return
			}
			val, ok := detail.Results.All[0].AsColorMatch()
			require.True(t, ok)
			require.NotNil(t, val)
		},
		"ocr": func(t *testing.T, detail *RecognitionDetail) {
			if len(detail.Results.All) == 0 {
				return
			}
			val, ok := detail.Results.All[0].AsOCR()
			require.True(t, ok)
			require.NotNil(t, val)
		},
		"nn_classify": func(t *testing.T, detail *RecognitionDetail) {
			if len(detail.Results.All) == 0 {
				return
			}
			for _, item := range detail.Results.All {
				val, ok := item.AsNeuralNetworkClassify()
				require.True(t, ok)
				require.NotNil(t, val)
			}
		},
		"nn_detect": func(t *testing.T, detail *RecognitionDetail) {
			if len(detail.Results.All) == 0 {
				return
			}
			val, ok := detail.Results.All[0].AsNeuralNetworkDetect()
			require.True(t, ok)
			require.NotNil(t, val)
		},
		"custom": func(t *testing.T, detail *RecognitionDetail) {
			if len(detail.Results.All) == 0 {
				return
			}
			val, ok := detail.Results.All[0].AsCustom()
			require.True(t, ok)
			require.NotNil(t, val)
			require.Equal(t, "custom-recognition-detail", val.Detail)
		},
		"and": func(t *testing.T, detail *RecognitionDetail) {
			require.Nil(t, detail.Results)
			require.NotNil(t, detail.CombinedResult)
		},
		"or": func(t *testing.T, detail *RecognitionDetail) {
			require.Nil(t, detail.Results)
			require.NotNil(t, detail.CombinedResult)
		},
	}

	for _, tc := range recognitionDetailTestCases() {
		detail, err := ctx.RunRecognitionDirect(tc.typ, tc.param, img)
		results.cases = append(results.cases, testRecognitionCaseResult{tc.name, tc.typ, detail, err, assertions[tc.name]})
	}
	a.results <- results

	return true
}

func requireRecognitionResultMatchesRaw(t *testing.T, result *RecognitionResult, raw map[string]any) {
	t.Helper()
	require.NotNil(t, result)

	resultJSON, err := json.Marshal(result.Value())
	require.NoError(t, err)

	resultMap := map[string]any{}
	require.NoError(t, json.Unmarshal(resultJSON, &resultMap))

	for key, rawVal := range raw {
		resultVal, ok := resultMap[key]
		require.True(t, ok, "result missing key: %s", key)
		require.Equal(t, rawVal, resultVal)
	}
}

func requireRecognitionResultsMatchRaw(t *testing.T, results *RecognitionResults, raw recognitionDetailRaw) {
	t.Helper()
	require.NotNil(t, results)
	require.Len(t, results.All, len(raw.All))
	require.Len(t, results.Filtered, len(raw.Filtered))

	for i, item := range raw.All {
		requireRecognitionResultMatchesRaw(t, results.All[i], item)
	}
	if raw.Best == nil {
		require.Nil(t, results.Best)
	} else {
		require.NotNil(t, results.Best, "expected Best to be parsed when raw.Best is present")
		requireRecognitionResultMatchesRaw(t, results.Best, raw.Best)
	}
	for i, item := range raw.Filtered {
		requireRecognitionResultMatchesRaw(t, results.Filtered[i], item)
	}
}

func requireRecognitionDetailMatchesRaw(t *testing.T, detail *RecognitionDetail) {
	t.Helper()
	require.NotNil(t, detail)
	if detail.Results == nil {
		require.True(t, detail.DetailJson == "" || detail.DetailJson == "{}" || detail.DetailJson == "null")
		return
	}

	raw := recognitionDetailRaw{}
	if detail.DetailJson != "" && detail.DetailJson != "{}" && detail.DetailJson != "null" {
		require.NoError(t, json.Unmarshal([]byte(detail.DetailJson), &raw))
	}
	requireRecognitionResultsMatchRaw(t, detail.Results, raw)
}

func requireRecognitionDetailMatchesCombinedRaw(t *testing.T, detail *RecognitionDetail) {
	t.Helper()
	require.NotNil(t, detail)
	require.NotNil(t, detail.CombinedResult)

	combined, err := parseCombinedResult([]byte(detail.DetailJson))
	require.NoError(t, err)
	require.Len(t, detail.CombinedResult, len(combined))

	for i, rawItem := range combined {
		gotItem := detail.CombinedResult[i]
		require.NotNil(t, gotItem)
		require.Equal(t, rawItem.ID, gotItem.ID)
		require.Equal(t, rawItem.Name, gotItem.Name)
		require.Equal(t, rawItem.Algorithm, gotItem.Algorithm)
		require.Equal(t, rawItem.Box, gotItem.Box)

		switch RecognitionType(rawItem.Algorithm) {
		case RecognitionTypeAnd, RecognitionTypeOr:
			requireRecognitionDetailMatchesCombinedRaw(t, gotItem)
		default:
			requireRecognitionDetailMatchesRaw(t, gotItem)
		}
	}
}

func TestRecognitionDetail_ResultMatchesRaw(t *testing.T) {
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
	resDir := "./test/data_set/PipelineSmoking/resource"
	bundleJob, err := res.PostBundle(resDir)
	require.NoError(t, err)
	isPathSet := bundleJob.Wait().Success()
	require.True(t, isPathSet)

	tasker := createTasker(t)
	defer tasker.Destroy()
	taskerBind(t, tasker, ctrl, res)

	err = res.RegisterCustomRecognition("TestRecognitionDetail_Custom", &testRecognitionDetailCustomRec{})
	require.NoError(t, err)

	resultsCh := make(chan testRecognitionDetailResult, 1)
	act := &testRecognitionDetailFromRecognitionAct{results: resultsCh}
	err = res.RegisterCustomAction("TestRecognitionDetail_ResultMatchesRawAct", act)
	require.NoError(t, err)

	pipeline := NewPipeline()
	testNode := NewNode("TestRecognitionDetail_ResultMatchesRaw").
		SetAction(ActCustom(CustomActionParam{CustomAction: "TestRecognitionDetail_ResultMatchesRawAct"}))
	pipeline.AddNode(testNode)

	taskJob, err := tasker.PostTask(testNode.Name, pipeline)
	require.NoError(t, err)
	got := taskJob.Wait().Success()
	require.True(t, got)

	select {
	case results := <-resultsCh:
		require.NoError(t, results.imageErr)
		require.True(t, results.imageAvailable)
		for _, result := range results.cases {
			t.Run(result.name, func(t *testing.T) {
				require.NoError(t, result.err)
				require.NotNil(t, result.detail)
				switch result.typ {
				case RecognitionTypeAnd, RecognitionTypeOr:
					requireRecognitionDetailMatchesCombinedRaw(t, result.detail)
				case RecognitionTypeDirectHit:
					require.Nil(t, result.detail.Results)
					requireRecognitionDetailMatchesRaw(t, result.detail)
				default:
					require.NotNil(t, result.detail.Results)
					requireRecognitionDetailMatchesRaw(t, result.detail)
				}
				require.NotNil(t, result.assert, "missing assertion for %s", result.name)
				result.assert(t, result.detail)
			})
		}
	default:
		t.Fatal("custom action callback was not called")
	}
}

func TestParseRecognitionResults_DecodeBranches(t *testing.T) {
	t.Run("DirectHitReturnsNil", func(t *testing.T) {
		results, err := parseRecognitionResults(string(RecognitionTypeDirectHit), []byte(`{"all":[]}`))
		require.NoError(t, err)
		require.Nil(t, results)
	})

	t.Run("EmptyDetailVariantsYieldEmptyNonNilContainers", func(t *testing.T) {
		for _, detail := range []string{"", "   ", "{}", "null"} {
			results, err := parseRecognitionResults(string(RecognitionTypeOCR), []byte(detail))
			require.NoError(t, err)
			require.NotNil(t, results)
			require.NotNil(t, results.All)
			require.Empty(t, results.All)
			require.NotNil(t, results.Filtered)
			require.Empty(t, results.Filtered)
			require.Nil(t, results.Best)
		}
	})

	t.Run("BestNullAndMissing", func(t *testing.T) {
		results, err := parseRecognitionResults(string(RecognitionTypeOCR),
			[]byte(`{"all":[{"box":[1,2,3,4],"text":"a","score":0.5}],"best":null,"filtered":[]}`))
		require.NoError(t, err)
		require.Nil(t, results.Best)
		require.Len(t, results.All, 1)

		results, err = parseRecognitionResults(string(RecognitionTypeOCR), []byte(`{"all":[],"filtered":[]}`))
		require.NoError(t, err)
		require.Nil(t, results.Best)
	})

	t.Run("AllAsSingleObject", func(t *testing.T) {
		results, err := parseRecognitionResults(string(RecognitionTypeOCR),
			[]byte(`{"all":{"box":[1,2,3,4],"text":"a","score":0.5},"best":null,"filtered":[]}`))
		require.NoError(t, err)
		require.Len(t, results.All, 1)
		val, ok := results.All[0].AsOCR()
		require.True(t, ok)
		require.Equal(t, Rect{1, 2, 3, 4}, val.Box)
		require.Equal(t, "a", val.Text)
		require.Equal(t, 0.5, val.Score)
	})

	t.Run("BestNonObjectIsSkipped", func(t *testing.T) {
		for _, best := range []string{"42", `"a"`, "[1]"} {
			results, err := parseRecognitionResults(string(RecognitionTypeOCR),
				[]byte(`{"all":[],"best":`+best+`,"filtered":[]}`))
			require.NoError(t, err)
			require.Nil(t, results.Best)
		}
	})

	t.Run("AllScalarYieldsEmptyWithoutError", func(t *testing.T) {
		for _, all := range []string{"42", `"a"`, "true"} {
			results, err := parseRecognitionResults(string(RecognitionTypeOCR),
				[]byte(`{"all":`+all+`,"best":null,"filtered":[]}`))
			require.NoError(t, err)
			require.NotNil(t, results)
			require.Empty(t, results.All)
		}
	})

	t.Run("UnknownAlgorithmErrors", func(t *testing.T) {
		results, err := parseRecognitionResults("Future", []byte(`{"all":[{}]}`))
		require.Error(t, err)
		require.Nil(t, results)
	})
}

func TestParseCustomRecognitionResult_DetailForms(t *testing.T) {
	t.Run("StringDetail", func(t *testing.T) {
		result, err := parseRecognitionResult(string(RecognitionTypeCustom),
			[]byte(`{"box":[1,2,3,4],"detail":"hello"}`))
		require.NoError(t, err)
		val, ok := result.AsCustom()
		require.True(t, ok)
		require.Equal(t, Rect{1, 2, 3, 4}, val.Box)
		require.Equal(t, "hello", val.Detail)
	})

	t.Run("ObjectDetailPassesThroughVerbatim", func(t *testing.T) {
		result, err := parseRecognitionResult(string(RecognitionTypeCustom),
			[]byte(`{"box":[1,2,3,4],"detail":{"k": 1,"v":[true,null]}}`))
		require.NoError(t, err)
		val, ok := result.AsCustom()
		require.True(t, ok)
		require.Equal(t, `{"k": 1,"v":[true,null]}`, val.Detail)
	})

	t.Run("NumberAndArrayDetailPassThrough", func(t *testing.T) {
		result, err := parseRecognitionResult(string(RecognitionTypeCustom),
			[]byte(`{"box":[0,0,0,0],"detail":42}`))
		require.NoError(t, err)
		val, ok := result.AsCustom()
		require.True(t, ok)
		require.Equal(t, "42", val.Detail)

		result, err = parseRecognitionResult(string(RecognitionTypeCustom),
			[]byte(`{"box":[0,0,0,0],"detail":[1,2]}`))
		require.NoError(t, err)
		val, ok = result.AsCustom()
		require.True(t, ok)
		require.Equal(t, "[1,2]", val.Detail)
	})

	t.Run("MissingDetailIsEmptyString", func(t *testing.T) {
		result, err := parseRecognitionResult(string(RecognitionTypeCustom),
			[]byte(`{"box":[1,2,3,4]}`))
		require.NoError(t, err)
		val, ok := result.AsCustom()
		require.True(t, ok)
		require.Equal(t, "", val.Detail)
	})

	t.Run("MalformedBoxErrors", func(t *testing.T) {
		result, err := parseRecognitionResult(string(RecognitionTypeCustom),
			[]byte(`{"box":"bad"}`))
		require.Error(t, err)
		require.Nil(t, result)
	})

	t.Run("ThroughParseRecognitionResults", func(t *testing.T) {
		results, err := parseRecognitionResults(string(RecognitionTypeCustom),
			[]byte(`{"all":[{"box":[1,2,3,4],"detail":"x"}],"best":null,"filtered":[]}`))
		require.NoError(t, err)
		require.Len(t, results.All, 1)
		val, ok := results.All[0].AsCustom()
		require.True(t, ok)
		require.Equal(t, "x", val.Detail)
	})
}

func TestParseRecognitionResults_FailureLeavesNoPartialResult(t *testing.T) {
	t.Run("MalformedItemInAll", func(t *testing.T) {
		results, err := parseRecognitionResults(string(RecognitionTypeOCR),
			[]byte(`{"all":[{"box":[1,2,3,4],"text":"a","score":"high"}],"best":null,"filtered":[]}`))
		require.Error(t, err)
		require.Nil(t, results)
	})

	t.Run("MalformedBest", func(t *testing.T) {
		results, err := parseRecognitionResults(string(RecognitionTypeOCR),
			[]byte(`{"all":[],"best":{"score":"high"},"filtered":[]}`))
		require.Error(t, err)
		require.Nil(t, results)
	})

	t.Run("MalformedFiltered", func(t *testing.T) {
		results, err := parseRecognitionResults(string(RecognitionTypeOCR),
			[]byte(`{"all":[],"best":null,"filtered":[{"box":"bad"}]}`))
		require.Error(t, err)
		require.Nil(t, results)
	})

	t.Run("CombinedMalformedItemDetail", func(t *testing.T) {
		combined, err := parseCombinedResult(
			[]byte(`[{"algorithm":"OCR","reco_id":1,"detail":{"all":[{"score":"x"}]}}]`))
		require.Error(t, err)
		require.Empty(t, combined)
	})

	t.Run("CombinedUnknownAlgorithmWithDetail", func(t *testing.T) {
		combined, err := parseCombinedResult(
			[]byte(`[{"algorithm":"Future","reco_id":1,"detail":{"all":[{}]}}]`))
		require.Error(t, err)
		require.Empty(t, combined)
	})

	t.Run("CombinedNullDetailTolerated", func(t *testing.T) {
		combined, err := parseCombinedResult(
			[]byte(`[{"algorithm":"Future","reco_id":1,"name":"n","detail":null}]`))
		require.NoError(t, err)
		require.Len(t, combined, 1)
		require.Equal(t, "Future", combined[0].Algorithm)
		require.Nil(t, combined[0].Results)
		require.Nil(t, combined[0].CombinedResult)
	})
}
