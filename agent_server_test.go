package maa

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

const agentServerStartupProbe = 50 * time.Millisecond

type agentServerSinkCase struct {
	name   string
	target *func(native.MaaEventCallback, uintptr) int64
	add    func() int64
}

var agentServerSinkCases = []agentServerSinkCase{
	{"Resource", &native.MaaAgentServerAddResourceSink, func() int64 { return AgentServerAddResourceSink(nil) }},
	{"Controller", &native.MaaAgentServerAddControllerSink, func() int64 { return AgentServerAddControllerSink(nil) }},
	{"Tasker", &native.MaaAgentServerAddTaskerSink, func() int64 { return AgentServerAddTaskerSink(nil) }},
	{"Context", &native.MaaAgentServerAddContextSink, func() int64 { return AgentServerAddContextSink(nil) }},
}

// prepareAgentServerState sets the Agent Server lifecycle phase for a test and
// restores the previous phase afterward. Tests using it must not run in
// parallel with tests that touch the Agent Server globals.
func prepareAgentServerState(t *testing.T, phase agentServerPhase) {
	t.Helper()

	originalPhase := agentServerState.Load()
	t.Cleanup(func() { agentServerState.Store(originalPhase) })
	agentServerState.Store(uint32(phase))
}

func TestAgentServer_ConcurrentShutDownCallsNativeOnce(t *testing.T) {
	prepareAgentServerState(t, agentServerStopped)

	var startupCalls, shutdownCalls atomic.Int64
	replaceNativeForTest(t, &native.MaaAgentServerStartUp, func(string) bool {
		startupCalls.Add(1)
		return true
	})
	replaceNativeForTest(t, &native.MaaAgentServerShutDown, func() {
		shutdownCalls.Add(1)
	})

	require.NoError(t, AgentServerStartUp("concurrent-shutdown"))
	require.EqualValues(t, agentServerRunningAttached, agentServerState.Load())

	const goroutines = 8
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range goroutines {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			AgentServerShutDown()
		}()
	}
	close(start)
	wg.Wait()

	require.EqualValues(t, 1, shutdownCalls.Load(), "concurrent shutdown must call native ShutDown exactly once")
	require.EqualValues(t, agentServerClosed, agentServerState.Load())

	// The Closed state must be observable: startup is rejected before the
	// native path, so the startup call count must not change.
	require.ErrorIs(t, AgentServerStartUp("restart"), ErrClosed)
	require.EqualValues(t, 1, startupCalls.Load(), "closed server must not enter the native startup path")
}

// TestAgentServer_StartUpGuardAgainstRacingShutDown pins the startup guard:
// a ShutDown that slips in between StartUp's configuration check and its
// acquisition of the lifecycle mutex closes the singleton first, and StartUp
// must then stay out of the native startup path and return ErrClosed instead
// of starting on the closed singleton and overwriting the terminal state.
// The invariant is asserted through sequence stamps: whenever both native
// calls run in an iteration, startup must have run before shutdown.
func TestAgentServer_StartUpGuardAgainstRacingShutDown(t *testing.T) {
	prepareAgentServerState(t, agentServerStopped)

	var seq, startupSeq, shutdownSeq atomic.Int64
	replaceNativeForTest(t, &native.MaaAgentServerStartUp, func(string) bool {
		startupSeq.Store(seq.Add(1))
		return true
	})
	replaceNativeForTest(t, &native.MaaAgentServerShutDown, func() {
		shutdownSeq.Store(seq.Add(1))
	})

	const iterations = 200
	for range iterations {
		prevStartup := startupSeq.Load()
		prevShutdown := shutdownSeq.Load()
		agentServerState.Store(uint32(agentServerStopped))

		var startErr error
		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			startErr = AgentServerStartUp("startup-guard")
		}()
		go func() {
			defer wg.Done()
			<-start
			AgentServerShutDown()
		}()
		close(start)
		wg.Wait()

		curStartup := startupSeq.Load()
		curShutdown := shutdownSeq.Load()
		require.Greater(t, curShutdown, prevShutdown, "shutdown must run in every iteration")
		require.EqualValues(t, agentServerClosed, agentServerState.Load(), "every iteration must end Closed")
		if curStartup > prevStartup {
			require.Less(t, curStartup, curShutdown,
				"native startup ran after native shutdown had already closed the singleton")
			require.NoError(t, startErr)
		} else {
			require.ErrorIs(t, startErr, ErrClosed,
				"startup that lost the race to shutdown must report ErrClosed")
		}
	}
}

func TestAgentServer_ConfigurationBoundary(t *testing.T) {
	prepareAgentServerState(t, agentServerStopped)

	for _, tc := range agentServerSinkCases {
		t.Run(tc.name, func(t *testing.T) {
			before := eventCallbackCount()
			calls := 0
			replaceNativeForTest(t, tc.target, func(native.MaaEventCallback, uintptr) int64 { calls++; return 0 })
			agentServerState.Store(uint32(agentServerStopped))
			for range 2 {
				require.Zero(t, tc.add())
			}
			require.Equal(t, before, eventCallbackCount())
			agentServerState.Store(uint32(agentServerRunningAttached))
			require.Zero(t, tc.add())
			require.Equal(t, 2, calls)
		})
	}
	agentServerState.Store(uint32(agentServerRunningAttached))
	require.ErrorIs(t, AgentServerRegisterCustomAction("busy", nil), ErrInUse)
	require.ErrorIs(t, AgentServerRegisterCustomRecognition("busy", nil), ErrInUse)
	replaceNativeForTest(t, &native.MaaAgentServerStartUp, func(string) bool { return false })
	agentServerState.Store(uint32(agentServerStopped))
	require.Error(t, AgentServerStartUp("failure"))
	require.EqualValues(t, agentServerStopped, agentServerState.Load())
	replaceNativeForTest(t, &native.MaaAgentServerStartUp, func(string) bool { return true })
	require.NoError(t, AgentServerStartUp("success"))
	require.ErrorIs(t, AgentServerStartUp("again"), ErrInUse)
}

func TestAgentServer_ShutDownIsTerminal(t *testing.T) {
	prepareAgentServerState(t, agentServerStopped)

	for _, tc := range []struct {
		name  string
		phase agentServerPhase
	}{
		{"BeforeStartUp", agentServerStopped},
		{"RunningAttached", agentServerRunningAttached},
		{"Joined", agentServerJoined},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agentServerState.Store(uint32(tc.phase))
			shutdownCalls, startupCalls, configurationCalls := 0, 0, 0
			replaceNativeForTest(t, &native.MaaAgentServerShutDown, func() { shutdownCalls++ })
			replaceNativeForTest(t, &native.MaaAgentServerStartUp, func(string) bool { startupCalls++; return true })
			replaceNativeForTest(t, &native.MaaAgentServerRegisterCustomAction, func(string, native.MaaCustomActionCallback, uintptr) bool {
				configurationCalls++
				return false
			})
			replaceNativeForTest(t, &native.MaaAgentServerRegisterCustomRecognition, func(string, native.MaaCustomRecognitionCallback, uintptr) bool {
				configurationCalls++
				return false
			})
			for _, sink := range agentServerSinkCases {
				replaceNativeForTest(t, sink.target, func(native.MaaEventCallback, uintptr) int64 {
					configurationCalls++
					return 0
				})
			}

			AgentServerShutDown()
			require.EqualValues(t, agentServerClosed, agentServerState.Load())
			require.ErrorIs(t, AgentServerStartUp("restart"), ErrClosed)
			require.Zero(t, startupCalls, "must not enter the native startup path after shutdown")
			require.ErrorIs(t, AgentServerRegisterCustomAction("closed", nil), ErrClosed)
			require.ErrorIs(t, AgentServerRegisterCustomRecognition("closed", nil), ErrClosed)
			before := eventCallbackCount()
			require.Zero(t, AgentServerAddResourceSink(nil))
			require.Zero(t, AgentServerAddControllerSink(nil))
			require.Zero(t, AgentServerAddTaskerSink(nil))
			require.Zero(t, AgentServerAddContextSink(nil))
			require.Equal(t, before, eventCallbackCount())
			require.Zero(t, configurationCalls, "closed configuration must not call native functions")
			AgentServerShutDown()
			require.Equal(t, 1, shutdownCalls, "repeated shutdown must not call native functions")
		})
	}
}

func TestAgentServer_CustomReplacement(t *testing.T) {
	prepareAgentServerState(t, agentServerStopped)

	for _, tc := range []struct {
		name     string
		register func(string) error
		ids      map[string]uint64
		exists   func(uint64) bool
		remove   func(uint64)
		stub     func(*testing.T, func(uintptr) bool)
	}{
		{"Action", func(name string) error {
			return AgentServerRegisterCustomAction(name, CustomActionFunc(func(*Context, *CustomActionArg) bool { return true }))
		}, agentServerActionIDs,
			func(id uint64) bool {
				customActionRunnerCallbackAgentsMutex.RLock()
				defer customActionRunnerCallbackAgentsMutex.RUnlock()
				_, ok := customActionRunnerCallbackAgents[id]
				return ok
			},
			func(id uint64) { unregisterCustomAction(id) },
			func(t *testing.T, f func(uintptr) bool) {
				replaceNativeForTest(t, &native.MaaAgentServerRegisterCustomAction, func(_ string, _ native.MaaCustomActionCallback, id uintptr) bool { return f(id) })
			}},
		{"Recognition", func(name string) error {
			return AgentServerRegisterCustomRecognition(name, CustomRecognitionFunc(func(*Context, *CustomRecognitionArg) (*CustomRecognitionResult, bool) { return nil, true }))
		}, agentServerRecognitionIDs,
			func(id uint64) bool {
				customRecognitionRunnerCallbackAgentsMutex.RLock()
				defer customRecognitionRunnerCallbackAgentsMutex.RUnlock()
				_, ok := customRecognitionRunnerCallbackAgents[id]
				return ok
			},
			func(id uint64) { unregisterCustomRecognition(id) },
			func(t *testing.T, f func(uintptr) bool) {
				replaceNativeForTest(t, &native.MaaAgentServerRegisterCustomRecognition, func(_ string, _ native.MaaCustomRecognitionCallback, id uintptr) bool { return f(id) })
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name := t.Name()
			t.Cleanup(func() { tc.remove(tc.ids[name]); delete(tc.ids, name) })
			accept := true
			var attempted uint64
			tc.stub(t, func(id uintptr) bool { attempted = uint64(id); return accept })
			require.NoError(t, tc.register(name))
			first := tc.ids[name]
			accept = false
			require.Error(t, tc.register(name))
			require.Equal(t, first, tc.ids[name])
			require.False(t, tc.exists(attempted))
			require.True(t, tc.exists(first))
			accept = true
			require.NoError(t, tc.register(name))
			require.Equal(t, attempted, tc.ids[name])
			require.False(t, tc.exists(first))
			require.True(t, tc.exists(attempted))
		})
	}
}

func TestAgentServer_ConfigurationBeforeStartUp(t *testing.T) {
	prepareAgentServerState(t, agentServerStopped)
	name := t.Name()
	t.Cleanup(func() {
		unregisterCustomAction(agentServerActionIDs[name])
		delete(agentServerActionIDs, name)
	})

	entered, release := make(chan struct{}), make(chan struct{})
	unblock := jobConcurrencyRelease(release)
	defer unblock()
	replaceNativeForTest(t, &native.MaaAgentServerRegisterCustomAction, func(string, native.MaaCustomActionCallback, uintptr) bool {
		close(entered)
		<-release
		return true
	})

	startupCalled := make(chan struct{}, 1)
	committed := make(chan bool, 1)
	replaceNativeForTest(t, &native.MaaAgentServerStartUp, func(string) bool {
		startupCalled <- struct{}{}
		committed <- agentServerActionIDs[name] != 0
		return true
	})

	registered, started := make(chan error, 1), make(chan error, 1)
	go func() {
		registered <- AgentServerRegisterCustomAction(name, CustomActionFunc(func(*Context, *CustomActionArg) bool { return true }))
	}()
	jobConcurrencyAwait(t, entered)

	startupStarted := make(chan struct{})
	go func() {
		close(startupStarted)
		started <- AgentServerStartUp(name)
	}()
	jobConcurrencyAwait(t, startupStarted)

	// StartUp must wait for the in-flight registration to commit before
	// entering native startup. If it reaches native startup while registration
	// is still blocked, the configuration mutex is not serializing the two calls.
	prematureStartup := false
	select {
	case <-startupCalled:
		prematureStartup = true
	case <-time.After(agentServerStartupProbe):
	}

	unblock()
	registerErr := jobConcurrencyAwait(t, registered)
	startErr := jobConcurrencyAwait(t, started)
	seenCommitted := jobConcurrencyAwait(t, committed)
	require.NoError(t, registerErr)
	require.NoError(t, startErr)
	require.False(t, prematureStartup, "native startup ran before configuration finished")
	require.True(t, seenCommitted, "native startup did not observe the committed custom action")
}
