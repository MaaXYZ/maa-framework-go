package maa

import (
	"testing"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

func TestToolkit_FindGamescopeInstances(t *testing.T) {
	destroyed := 0
	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceListCreate, func() uintptr { return 1 })
	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceListDestroy, func(handle uintptr) {
		require.Equal(t, uintptr(1), handle)
		destroyed++
	})
	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceFindAll, func(buffer uintptr) bool { return buffer == 1 })
	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceListSize, func(list uintptr) uint64 { return 2 })
	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceListAt, func(list uintptr, index uint64) uintptr { return uintptr(index + 10) })
	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceGetDisplayNo, func(instance uintptr) uint32 { return uint32(instance - 10) })
	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceGetPipeWireNodeId, func(instance uintptr) uint32 { return uint32(instance + 100) })
	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceGetEisSocketPath, func(instance uintptr) string { return "socket" })

	instances, err := FindGamescopeInstances()
	require.NoError(t, err)
	require.Equal(t, []*GamescopeInstance{
		{DisplayNo: 0, PipeWireNodeID: 110, EisSocketPath: "socket"},
		{DisplayNo: 1, PipeWireNodeID: 111, EisSocketPath: "socket"},
	}, instances)
	require.Equal(t, 1, destroyed)

	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceListSize, func(uintptr) uint64 { return 0 })
	instances, err = FindGamescopeInstances()
	require.NoError(t, err)
	require.NotNil(t, instances)
	require.Empty(t, instances)
	require.Equal(t, 2, destroyed)

	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceListSize, func(uintptr) uint64 { return 2 })
	replaceNativeForTest(t, &native.MaaToolkitGamescopeInstanceFindAll, func(uintptr) bool { return false })
	instances, err = FindGamescopeInstances()
	require.Error(t, err)
	require.Nil(t, instances)
	require.Equal(t, 3, destroyed)
}
