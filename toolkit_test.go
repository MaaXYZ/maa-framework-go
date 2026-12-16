package maa

import (
	"testing"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

func TestToolkit_ConfigInitOptionFailure(t *testing.T) {
	var gotUserPath, gotDefaultJSON string
	called := false
	replaceNativeForTest(t, &native.MaaToolkitConfigInitOption, func(userPath, defaultJson string) bool {
		called = true
		gotUserPath, gotDefaultJSON = userPath, defaultJson
		return false
	})

	err := ConfigInitOption("my-path", `{"logging":false}`)
	require.Error(t, err)
	require.True(t, called)
	require.Equal(t, "my-path", gotUserPath)
	require.Equal(t, `{"logging":false}`, gotDefaultJSON)
}
