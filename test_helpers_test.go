package maa

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const testChildKillWait = 5 * time.Second

func intPointer(value int) *int {
	return &value
}

func durationPointer(value time.Duration) *time.Duration {
	return &value
}

func resetJSONCodecForTest(t *testing.T) {
	t.Helper()
	ResetJSONCodec()
	t.Cleanup(ResetJSONCodec)
}

func requireControllerCreateFailure(t *testing.T, create func() (*Controller, error)) {
	t.Helper()
	ctrl, err := create()
	require.Error(t, err)
	require.Nil(t, ctrl)
}

func requireControllerRejectedBeforeNative(t *testing.T, calls *int, create func() (*Controller, error)) {
	t.Helper()
	before := *calls
	requireControllerCreateFailure(t, create)
	require.Equal(t, before, *calls, "invalid input must be rejected before reaching native code")
}

func requireOwnedControllerCreated(t *testing.T, ctrl *Controller, before int64) {
	t.Helper()
	require.NotNil(t, ctrl)
	require.Equal(t, before+1, liveNativeObjects.Load())
}

func requireOwnedControllerDestroyed(t *testing.T, ctrl *Controller, before int64, destroyed func() int) {
	t.Helper()
	require.NoError(t, ctrl.Destroy())
	require.NoError(t, ctrl.Destroy())
	if destroyed != nil {
		require.Equal(t, 1, destroyed(), "Destroy must be idempotent")
	}
	require.Equal(t, before, liveNativeObjects.Load())
}

type trinaryStep[T comparable] struct {
	name  string
	value *T
	want  T
}

func runTrinaryInheritance[T comparable](t *testing.T, steps []trinaryStep[T], apply func(*T), read func(*testing.T) T) {
	t.Helper()
	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			apply(step.value)
			require.Equal(t, step.want, read(t))
		})
	}
}

type testChildProcess struct {
	cmd     *exec.Cmd
	done    chan error
	exited  bool
	exitErr error
	logPath string
}

func startTestChildProcess(t *testing.T, cmd *exec.Cmd, logPath string) *testChildProcess {
	t.Helper()
	logFile, err := os.Create(logPath)
	require.NoError(t, err)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	require.NoError(t, cmd.Start())
	require.NoError(t, logFile.Close())

	child := &testChildProcess{
		cmd:     cmd,
		done:    make(chan error, 1),
		logPath: logPath,
	}
	go func() { child.done <- cmd.Wait() }()
	t.Cleanup(func() {
		if child.killAndReap() {
			return
		}
		t.Errorf("child process %s did not exit after kill\n%s", filepath.Base(cmd.Path), readTestLog(logPath))
	})
	return child
}

func (c *testChildProcess) recordExit(err error) {
	c.exited = true
	c.exitErr = err
}

func (c *testChildProcess) pollExit() bool {
	if !c.exited {
		select {
		case err := <-c.done:
			c.recordExit(err)
		default:
		}
	}
	return c.exited
}

func (c *testChildProcess) wait(t *testing.T, timeout time.Duration, timeoutMessage string) error {
	t.Helper()
	if c.pollExit() {
		return c.exitErr
	}
	select {
	case err := <-c.done:
		c.recordExit(err)
		return err
	case <-time.After(timeout):
		return errors.New(timeoutMessage)
	}
}

func (c *testChildProcess) killAndReap() bool {
	if c.pollExit() {
		return true
	}
	if err := c.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return false
	}
	select {
	case err := <-c.done:
		c.recordExit(err)
		return true
	case <-time.After(testChildKillWait):
		return false
	}
}

func waitForTestFile(t *testing.T, path string, timeout, poll time.Duration, watch *testChildProcess, exitMsg, timeoutMsg string) {
	t.Helper()
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	tick := time.NewTicker(poll)
	defer tick.Stop()
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if watch != nil {
			select {
			case err := <-watch.done:
				watch.recordExit(err)
				t.Fatalf("%s: %v\n%s", exitMsg, err, readTestLog(watch.logPath))
			case <-deadline.C:
				t.Fatal(timeoutMsg)
			case <-tick.C:
			}
			continue
		}
		select {
		case <-deadline.C:
			t.Fatal(timeoutMsg)
		case <-tick.C:
		}
	}
}

func readTestLog(path string) string {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err.Error()
	}
	return string(data)
}

func replaceNativeForTest[T any](t *testing.T, target *T, replacement T) func() {
	t.Helper()
	original := *target
	*target = replacement
	restored := false
	restore := func() {
		if restored {
			return
		}
		restored = true
		*target = original
	}
	t.Cleanup(restore)
	return restore
}

func eventCallbackCount() int {
	eventCallbacksMutex.RLock()
	defer eventCallbacksMutex.RUnlock()
	return len(eventCallbacks)
}
