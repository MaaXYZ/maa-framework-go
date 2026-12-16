package maa

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRect_UnmarshalJSON_Shapes(t *testing.T) {
	t.Run("two-element point expands to a 1x1 rect", func(t *testing.T) {
		var r Rect
		require.NoError(t, unmarshalJSON([]byte(`[5,10]`), &r))
		require.Equal(t, Rect{5, 10, 1, 1}, r)
	})

	t.Run("four-element rect decodes as-is", func(t *testing.T) {
		var r Rect
		require.NoError(t, unmarshalJSON([]byte(`[1,2,3,4]`), &r))
		require.Equal(t, Rect{1, 2, 3, 4}, r)
	})

	t.Run("invalid shapes are rejected", func(t *testing.T) {
		for _, input := range []string{
			`[1,2,3]`, `[1,2,3,4,5]`, `[]`, `null`, `["a","b"]`, `[1.5,2]`,
			`[null,2]`, `5`, `"rect"`, `{"x":1}`,
		} {
			var r Rect
			require.Error(t, unmarshalJSON([]byte(input), &r), "input %s", input)
		}
	})

	t.Run("destination is preserved on error", func(t *testing.T) {
		r := Rect{7, 8, 9, 10}
		require.Error(t, unmarshalJSON([]byte(`[1,2,3]`), &r))
		require.Equal(t, Rect{7, 8, 9, 10}, r)
	})
}

func TestStringList_JSON(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  StringList
	}{
		{`"Cat"`, StringList{"Cat"}},
		{`""`, StringList{""}},
		{` ["Cat","Dog"] `, StringList{"Cat", "Dog"}},
		{`[]`, StringList{}},
	} {
		t.Run(tc.input, func(t *testing.T) {
			var got StringList
			require.NoError(t, json.Unmarshal([]byte(tc.input), &got))
			require.Equal(t, tc.want, got)
		})
	}
}

func TestStringList_RejectInvalidJSON(t *testing.T) {
	for _, input := range []string{
		`null`, `true`, `false`, `1`, `1.5`, `{}`, `[null]`, `["Cat",1]`, `["Cat",`,
	} {
		t.Run(input, func(t *testing.T) {
			got := StringList{"original"}
			require.Error(t, json.Unmarshal([]byte(input), &got))
			require.Equal(t, StringList{"original"}, got)
		})
	}
}

func TestStringList_ParamFields(t *testing.T) {
	t.Run("classify labels accept a scalar", func(t *testing.T) {
		var param NeuralNetworkClassifyParam
		require.NoError(t, json.Unmarshal([]byte(`{"labels":"Cat"}`), &param))
		require.Equal(t, StringList{"Cat"}, param.Labels)
	})
	t.Run("detect labels accept a scalar", func(t *testing.T) {
		var param NeuralNetworkDetectParam
		require.NoError(t, json.Unmarshal([]byte(`{"labels":"Cat"}`), &param))
		require.Equal(t, StringList{"Cat"}, param.Labels)
	})
	t.Run("ocr expected accepts a scalar", func(t *testing.T) {
		var param OCRParam
		require.NoError(t, json.Unmarshal([]byte(`{"expected":"Cat"}`), &param))
		require.Equal(t, StringList{"Cat"}, param.Expected)
	})
	t.Run("labels null is rejected", func(t *testing.T) {
		param := NeuralNetworkClassifyParam{Labels: StringList{"original"}}
		require.Error(t, json.Unmarshal([]byte(`{"labels":null}`), &param))
		require.Equal(t, StringList{"original"}, param.Labels)
	})
	for _, tc := range []struct {
		name  string
		key   string
		param any
	}{
		{"classify labels", "labels", NeuralNetworkClassifyParam{Labels: StringList{}}},
		{"detect labels", "labels", NeuralNetworkDetectParam{Labels: StringList{}}},
		{"ocr expected", "expected", OCRParam{Expected: StringList{}}},
	} {
		t.Run(tc.name+" empty list marshals as []", func(t *testing.T) {
			data, err := json.Marshal(tc.param)
			require.NoError(t, err)
			require.JSONEq(t, `{"`+tc.key+`":[]}`, string(data))
		})
	}
	for _, tc := range []struct {
		name  string
		param any
	}{
		{"classify labels", NeuralNetworkClassifyParam{Labels: nil}},
		{"detect labels", NeuralNetworkDetectParam{Labels: nil}},
		{"ocr expected", OCRParam{Expected: nil}},
	} {
		t.Run(tc.name+" nil list is omitted", func(t *testing.T) {
			data, err := json.Marshal(tc.param)
			require.NoError(t, err)
			require.JSONEq(t, `{}`, string(data))
		})
	}
}
