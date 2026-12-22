package maa

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/buffer"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

func stubAgentClientCreation(t *testing.T) (
	createV2 func() int,
	createTcp func() int,
	identifiers func() []string,
	ports func() []uint16,
) {
	t.Helper()

	var v2Calls, tcpCalls int
	var v2Identifiers []string
	var tcpPorts []uint16
	replaceNativeForTest(t, &native.MaaAgentClientCreateV2, func(identifier uintptr) uintptr {
		v2Calls++
		v2Identifiers = append(v2Identifiers, buffer.NewStringBufferByHandle(identifier).Get())
		return 12345
	})
	replaceNativeForTest(t, &native.MaaAgentClientCreateTcp, func(port uint16) uintptr {
		tcpCalls++
		tcpPorts = append(tcpPorts, port)
		return 23456
	})
	replaceNativeForTest(t, &native.MaaAgentClientDestroy, func(uintptr) {})
	return func() int { return v2Calls },
		func() int { return tcpCalls },
		func() []string { return v2Identifiers },
		func() []uint16 { return tcpPorts }
}

func TestAgentClient_CreationModesAndOptionPriority(t *testing.T) {
	for _, tc := range []struct {
		name      string
		opts      []AgentClientOption
		wantV2    int
		wantTcp   int
		wantIdent string
		wantPorts []uint16
	}{
		{name: "NoOptionDefaultsToIdentifier", wantV2: 1, wantTcp: 0, wantIdent: ""},
		{name: "IdentifierOnly", opts: []AgentClientOption{WithIdentifier("mode-id")}, wantV2: 1, wantTcp: 0, wantIdent: "mode-id"},
		{name: "TcpPortOnly", opts: []AgentClientOption{WithTcpPort(5555)}, wantV2: 0, wantTcp: 1, wantPorts: []uint16{5555}},
		{name: "IdentifierThenTcpPortUsesTcp", opts: []AgentClientOption{WithIdentifier("mode-id"), WithTcpPort(5555)}, wantV2: 0, wantTcp: 1, wantPorts: []uint16{5555}},
		{name: "TcpPortThenIdentifierUsesIdentifier", opts: []AgentClientOption{WithTcpPort(5555), WithIdentifier("mode-id")}, wantV2: 1, wantTcp: 0, wantIdent: "mode-id"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			createV2, createTcp, identifiers, ports := stubAgentClientCreation(t)

			client, err := NewAgentClient(tc.opts...)
			require.NoError(t, err)
			require.NotNil(t, client)
			t.Cleanup(func() { require.NoError(t, client.Destroy()) })

			require.Equal(t, tc.wantV2, createV2(), "MaaAgentClientCreateV2 call count")
			require.Equal(t, tc.wantTcp, createTcp(), "MaaAgentClientCreateTcp call count")
			require.Equal(t, tc.wantPorts, ports(), "port passed to MaaAgentClientCreateTcp")
			if tc.wantV2 > 0 {
				require.Equal(t, []string{tc.wantIdent}, identifiers(), "identifier passed to MaaAgentClientCreateV2")
			}
		})
	}
}

func TestAgentClient_CreateV2FailureReturnsError(t *testing.T) {
	replaceNativeForTest(t, &native.MaaAgentClientCreateV2, func(uintptr) uintptr { return 0 })

	client, err := NewAgentClient(WithIdentifier("unused"))
	require.Error(t, err)
	require.Nil(t, client)
}

func newValidationAgentClient(t *testing.T) (client *AgentClient, setTimeoutCalls func() []int64) {
	t.Helper()

	stubAgentClientCreation(t)
	client, err := NewAgentClient(WithIdentifier("validation"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, client.Destroy()) })

	var calls []int64
	replaceNativeForTest(t, &native.MaaAgentClientSetTimeout, func(_ uintptr, milliseconds int64) bool {
		calls = append(calls, milliseconds)
		return true
	})
	return client, func() []int64 { return calls }
}

func TestAgentClient_SetTimeoutRounding(t *testing.T) {
	for _, tc := range []struct {
		name       string
		duration   time.Duration
		wantMillis int64
	}{
		{"ExplicitZeroPassesThrough", 0, 0},
		{"SubMillisecondRoundsUpToOne", 999 * time.Microsecond, 1},
		{"ExactMillisecondStaysOne", time.Millisecond, 1},
		{"MillisecondFractionTruncatesToOne", 1500 * time.Microsecond, 1},
		{"TwoMillisecondsStayTwo", 2 * time.Millisecond, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, setTimeoutCalls := newValidationAgentClient(t)

			require.NoError(t, client.SetTimeout(tc.duration))
			require.Equal(t, []int64{tc.wantMillis}, setTimeoutCalls())
		})
	}
}

func TestAgentClient_ValidationSentinels(t *testing.T) {
	t.Run("NegativeTimeoutRejectedBeforeNative", func(t *testing.T) {
		client, setTimeoutCalls := newValidationAgentClient(t)
		require.ErrorIs(t, client.SetTimeout(-time.Second), ErrInvalidTimeout)
		require.Empty(t, setTimeoutCalls(), "negative timeout must not reach native SetTimeout")
	})

	t.Run("BindResourceNil", func(t *testing.T) {
		client, _ := newValidationAgentClient(t)
		require.ErrorIs(t, client.BindResource(nil), ErrInvalidResource)
	})

	t.Run("RegisterControllerSinkZeroValue", func(t *testing.T) {
		client, _ := newValidationAgentClient(t)
		require.ErrorIs(t, client.RegisterControllerSink(Controller{}), ErrInvalidController)
	})

	t.Run("RegisterTaskerSinkZeroValue", func(t *testing.T) {
		client, _ := newValidationAgentClient(t)
		require.ErrorIs(t, client.RegisterTaskerSink(Tasker{}), ErrInvalidTasker)
	})

	t.Run("NilClient", func(t *testing.T) {
		var client *AgentClient
		require.NoError(t, client.Destroy())
		_, err := client.Identifier()
		require.ErrorIs(t, err, ErrInvalidAgentClient)
	})
}

func TestAgentClient_MethodsAfterDestroy(t *testing.T) {
	client, err := NewAgentClient(WithIdentifier("post-destroy-client"))
	require.NoError(t, err)

	// Sanity: the client works before destruction. Explicit identifier
	// preservation is pinned by TestAgentClient_IdentifierExplicit.
	_, err = client.Identifier()
	require.NoError(t, err)

	require.NoError(t, client.Destroy())

	_, err = client.Identifier()
	require.ErrorIs(t, err, ErrClosed)
	require.ErrorIs(t, client.SetTimeout(0), ErrClosed)
	require.ErrorIs(t, client.Connect(), ErrClosed)
	require.False(t, client.Connected())
	require.False(t, client.Alive())

	// Destroy stays a nil-error no-op on an already-closed client.
	require.NoError(t, client.Destroy())
}

// Role and coordination markers for the server child invocation of this test
// binary. The parent keeps its own process free of agent-server state; the
// child owns the server singleton and exits after the client disconnects.
const (
	agentClientTcpRoleEnv  = "MAA_AGENT_CLIENT_TCP_TEST_ROLE"
	agentClientTcpPortEnv  = "MAA_AGENT_CLIENT_TCP_TEST_PORT"
	agentClientTcpReadyEnv = "MAA_AGENT_CLIENT_TCP_TEST_READY"

	agentClientTcpRoleServer = "server"

	agentClientTcpReadyWait = 10 * time.Second
	agentClientTcpExitWait  = 10 * time.Second
	agentClientTcpPollEvery = 20 * time.Millisecond
)

// TestAgentClient_IdentifierAutoGenerated pins that an empty identifier makes
// the native layer generate a non-empty identifier for the client.
func TestAgentClient_IdentifierAutoGenerated(t *testing.T) {
	client, err := NewAgentClient(WithIdentifier(""))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, client.Destroy()) })

	identifier, err := client.Identifier()
	require.NoError(t, err)
	require.NotEmpty(t, identifier, "empty identifier must be auto-generated")
}

// TestAgentClient_IdentifierExplicit pins that a non-empty identifier is
// preserved verbatim by the native client.
func TestAgentClient_IdentifierExplicit(t *testing.T) {
	const fixed = "maa-go-e2e-fixed-id"
	client, err := NewAgentClient(WithIdentifier(fixed))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, client.Destroy()) })

	identifier, err := client.Identifier()
	require.NoError(t, err)
	require.Equal(t, fixed, identifier)
}

// TestAgentClient_TcpPortIdentifierAndPairing pins the TCP creation mode end to
// end. The parent creates a TCP client on an OS-selected port and checks that
// Identifier reports that port as a numeric string; a child process then starts
// a real Agent Server on exactly that port, and the parent connects, probes,
// and disconnects against it. The parent never touches agent-server APIs, so
// the server singleton lives only in the child.
func TestAgentClient_TcpPortIdentifierAndPairing(t *testing.T) {
	if os.Getenv(agentClientTcpRoleEnv) == agentClientTcpRoleServer {
		runAgentClientTcpServerHelper(t)
		return
	}

	client, err := NewAgentClient(WithTcpPort(0))
	require.NoError(t, err)

	// Registered before any fallible step so an early failure still destroys
	// the client; Destroy is idempotent, and the closure reads connected and
	// res by reference.
	connected := false
	var res *Resource
	t.Cleanup(func() {
		if connected {
			_ = client.Disconnect()
		}
		require.NoError(t, client.Destroy())
		if res != nil {
			require.NoError(t, res.Destroy())
		}
	})

	portIdentifier, err := client.Identifier()
	require.NoError(t, err)
	port, err := strconv.Atoi(portIdentifier)
	require.NoError(t, err, "TCP client identifier must be the numeric port, got %q", portIdentifier)
	require.Greater(t, port, 0, "port 0 must be replaced by the OS-selected port")

	dir := t.TempDir()
	readyPath := filepath.Join(dir, "server-ready")
	logPath := filepath.Join(dir, "server.log")
	server := startAgentClientTcpServer(t, portIdentifier, readyPath, logPath)

	waitAgentClientTcpReady(t, readyPath, server, logPath)

	require.NoError(t, client.SetTimeout(5*time.Second))
	res, err = NewResource()
	require.NoError(t, err)
	require.NoError(t, client.BindResource(res))
	require.NoError(t, client.Connect(), "connect failed; server log:\n%s", readTestLog(logPath))
	connected = true
	require.True(t, client.Connected())
	require.True(t, client.Alive())

	require.NoError(t, client.Disconnect())
	connected = false
	require.NoError(t, client.Destroy())
	require.NoError(t, res.Destroy())
	res = nil

	// Join in the child returns once the client disconnects, so the child must
	// exit cleanly after finishing its own shutdown sequence.
	waitErr := server.wait(t, agentClientTcpExitWait, "agent server child did not exit after disconnect; log:\n"+readTestLog(logPath))
	require.NoError(t, waitErr, "agent server child failed; log:\n%s", readTestLog(logPath))
}

// runAgentClientTcpServerHelper starts a real Agent Server bound to the given
// TCP port inside the child process. TestMain has already initialized the
// framework. Join blocks until the paired client disconnects; the subsequent
// ShutDown lets the child exit cleanly.
func runAgentClientTcpServerHelper(t *testing.T) {
	t.Helper()

	port := os.Getenv(agentClientTcpPortEnv)
	readyPath := os.Getenv(agentClientTcpReadyEnv)
	require.NotEmpty(t, port)
	require.NotEmpty(t, readyPath)

	require.NoError(t, AgentServerStartUp(port))
	require.NoError(t, os.WriteFile(readyPath, []byte("ready"), 0o600))
	AgentServerJoin()
	AgentServerShutDown()
}

func startAgentClientTcpServer(t *testing.T, port, readyPath, logPath string) *testChildProcess {
	t.Helper()
	cmd := exec.Command(os.Args[0],
		"-test.run=^TestAgentClient_TcpPortIdentifierAndPairing$",
		"-test.count=1",
		"-test.v",
	)
	cmd.Env = append(os.Environ(),
		agentClientTcpRoleEnv+"="+agentClientTcpRoleServer,
		agentClientTcpPortEnv+"="+port,
		agentClientTcpReadyEnv+"="+readyPath,
	)
	return startTestChildProcess(t, cmd, logPath)
}

// waitAgentClientTcpReady polls for the child's ready file, failing early when
// the child exits before the server came up.
func waitAgentClientTcpReady(t *testing.T, readyPath string, server *testChildProcess, logPath string) {
	t.Helper()
	waitForTestFile(t, readyPath, agentClientTcpReadyWait, agentClientTcpPollEvery, server,
		"agent server child exited before becoming ready",
		"timed out waiting for the agent server child; log:\n"+readTestLog(logPath))
}
