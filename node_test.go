package maa

import (
	"testing"

	"github.com/stretchr/testify/require"
)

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
