package maa

import (
	"errors"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
)

// GamescopeInstance describes a running gamescope instance.
type GamescopeInstance struct {
	DisplayNo      uint32
	PipeWireNodeID uint32
	EisSocketPath  string
}

// FindGamescopeInstances finds running gamescope instances, ordered by display number.
// An empty slice means no instances were found. A zero PipeWireNodeID or empty
// EisSocketPath means the corresponding capture or input endpoint is unavailable.
func FindGamescopeInstances() ([]*GamescopeInstance, error) {
	listHandle := native.MaaToolkitGamescopeInstanceListCreate()
	if listHandle == 0 {
		return nil, errors.New("failed to create gamescope instance list")
	}
	defer native.MaaToolkitGamescopeInstanceListDestroy(listHandle)

	if !native.MaaToolkitGamescopeInstanceFindAll(listHandle) {
		return nil, errors.New("failed to find gamescope instances")
	}

	size := native.MaaToolkitGamescopeInstanceListSize(listHandle)
	list := make([]*GamescopeInstance, size)
	for i := uint64(0); i < size; i++ {
		instance := native.MaaToolkitGamescopeInstanceListAt(listHandle, i)
		if instance == 0 {
			return nil, errors.New("failed to get gamescope instance")
		}
		list[i] = &GamescopeInstance{
			DisplayNo:      native.MaaToolkitGamescopeInstanceGetDisplayNo(instance),
			PipeWireNodeID: native.MaaToolkitGamescopeInstanceGetPipeWireNodeId(instance),
			EisSocketPath:  native.MaaToolkitGamescopeInstanceGetEisSocketPath(instance),
		}
	}
	return list, nil
}
