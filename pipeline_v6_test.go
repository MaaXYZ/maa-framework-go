package maa

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPipeline6PointMethods(t *testing.T) {
	for _, action := range []*Action{
		ActClick(ClickParam{TargetMethod: PointMethodCenter}),
		ActLongPress(LongPressParam{TargetMethod: PointMethodUniform}),
		ActTouchDown(TouchDownParam{TargetMethod: PointMethodUniformInset}),
		ActTouchMove(TouchMoveParam{TargetMethod: PointMethodGaussian}),
		ActScroll(ScrollParam{TargetMethod: PointMethodCenter}),
		ActSwipe(SwipeParam{BeginMethod: PointMethodCenter, EndMethod: PointMethodUniformInset}),
		ActMultiSwipe(MultiSwipeItem{BeginMethod: PointMethodUniform, EndMethod: PointMethodGaussian}),
	} {
		t.Run(string(action.Type), func(t *testing.T) {
			encoded, err := json.Marshal(action)
			require.NoError(t, err)
			require.Contains(t, string(encoded), "_method")
			var decoded Action
			require.NoError(t, json.Unmarshal(encoded, &decoded))
			require.Equal(t, *action, decoded)
		})
	}
}

func TestPipeline6BindTarget(t *testing.T) {
	timeout := int32(0)
	want := BindTargetParam{Win32: Win32Target{Method: "Window", WindowRegex: "^Example Game$"}, BindTimeout: &timeout}
	const param = `{"win32":{"method":"Window","window_regex":"^Example Game$"},"bind_timeout":0}`
	encoded, err := json.Marshal(ActBindTarget(want))
	require.NoError(t, err)
	require.JSONEq(t, `{"type":"BindTarget","param":`+param+`}`, string(encoded))
	var node Node
	require.NoError(t, json.Unmarshal([]byte(`{"action":"BindTarget","win32":{"method":"Window","window_regex":"^Example Game$"},"bind_timeout":0}`), &node))
	require.Equal(t, &want, node.Action.Param)
	detail, err := parseActionResult("BindTarget", param)
	require.NoError(t, err)
	actual, ok := detail.AsBindTarget()
	require.True(t, ok)
	require.Equal(t, &want, actual)
}

func TestPipeline6OCROverrides(t *testing.T) {
	const data = `{"engine":"WeChatOCR","condition":"$1 < $2","threshold":0}`
	var p OCRParam
	require.NoError(t, json.Unmarshal([]byte(data), &p))
	require.Equal(t, OCREngineWeChatOCR, p.Engine)
	require.Equal(t, "$1 < $2", *p.Condition)
	encoded, err := json.Marshal(RecOCR(p).Param)
	require.NoError(t, err)
	require.JSONEq(t, data, string(encoded))
	require.NoError(t, json.Unmarshal([]byte(`{"condition":""}`), &p))
	encoded, err = json.Marshal(p)
	require.NoError(t, err)
	require.JSONEq(t, `{"engine":"WeChatOCR","condition":"","threshold":0}`, string(encoded))
	encoded, err = json.Marshal(OCRParam{})
	require.NoError(t, err)
	require.JSONEq(t, "{}", string(encoded))
}
