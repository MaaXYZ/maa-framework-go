package maa

import (
	"testing"
	"time"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/buffer"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/stretchr/testify/require"
)

func stubAgentClientCreation(t *testing.T) (createV2 func() int, createTcp func() int, identifiers func() []string) {
	t.Helper()

	var v2Calls, tcpCalls int
	var v2Identifiers []string
	replaceNativeForTest(t, &native.MaaAgentClientCreateV2, func(identifier uintptr) uintptr {
		v2Calls++
		v2Identifiers = append(v2Identifiers, buffer.NewStringBufferByHandle(identifier).Get())
		return 12345
	})
	replaceNativeForTest(t, &native.MaaAgentClientCreateTcp, func(port uint16) uintptr {
		tcpCalls++
		return 23456
	})
	replaceNativeForTest(t, &native.MaaAgentClientDestroy, func(uintptr) {})
	return func() int { return v2Calls },
		func() int { return tcpCalls },
		func() []string { return v2Identifiers }
}

func TestAgentClient_CreationModesAndOptionPriority(t *testing.T) {
	for _, tc := range []struct {
		name      string
		opts      []AgentClientOption
		wantV2    int
		wantTcp   int
		wantIdent string
	}{
		{name: "NoOptionDefaultsToIdentifier", wantV2: 1, wantTcp: 0, wantIdent: ""},
		{name: "IdentifierOnly", opts: []AgentClientOption{WithIdentifier("mode-id")}, wantV2: 1, wantTcp: 0, wantIdent: "mode-id"},
		{name: "TcpPortOnly", opts: []AgentClientOption{WithTcpPort(5555)}, wantV2: 0, wantTcp: 1},
		{name: "IdentifierThenTcpPortUsesTcp", opts: []AgentClientOption{WithIdentifier("mode-id"), WithTcpPort(5555)}, wantV2: 0, wantTcp: 1},
		{name: "TcpPortThenIdentifierUsesIdentifier", opts: []AgentClientOption{WithTcpPort(5555), WithIdentifier("mode-id")}, wantV2: 1, wantTcp: 0, wantIdent: "mode-id"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			createV2, createTcp, identifiers := stubAgentClientCreation(t)

			client, err := NewAgentClient(tc.opts...)
			require.NoError(t, err)
			require.NotNil(t, client)
			t.Cleanup(func() { require.NoError(t, client.Destroy()) })

			require.Equal(t, tc.wantV2, createV2(), "MaaAgentClientCreateV2 call count")
			require.Equal(t, tc.wantTcp, createTcp(), "MaaAgentClientCreateTcp call count")
			if tc.wantV2 > 0 {
				require.Equal(t, []string{tc.wantIdent}, identifiers(), "identifier passed to MaaAgentClientCreateV2")
			}
		})
	}
}

func TestAgentClient_TcpCreationForwardsPort(t *testing.T) {
	var ports []uint16
	replaceNativeForTest(t, &native.MaaAgentClientCreateTcp, func(port uint16) uintptr { ports = append(ports, port); return 23456 })
	replaceNativeForTest(t, &native.MaaAgentClientDestroy, func(uintptr) {})

	client, err := NewAgentClient(WithTcpPort(5555))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, client.Destroy()) })

	require.Equal(t, []uint16{5555}, ports)
}

func TestAgentClient_CreateV2FailureReturnsError(t *testing.T) {
	replaceNativeForTest(t, &native.MaaAgentClientCreateV2, func(uintptr) uintptr { return 0 })

	client, err := NewAgentClient(WithIdentifier("unused"))
	require.Error(t, err)
	require.Nil(t, client)
}

// TestAgentClient_CreateTcpFailureReturnsError pins the defensive TCP-side
// failure contract; upstream cannot currently return a null handle from
// MaaAgentClientCreateTcp, so this path is only reachable through the stub.
func TestAgentClient_CreateTcpFailureReturnsError(t *testing.T) {
	replaceNativeForTest(t, &native.MaaAgentClientCreateTcp, func(uint16) uintptr { return 0 })

	client, err := NewAgentClient(WithTcpPort(1))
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
		{"OneNanosecondRoundsUpToOne", 1 * time.Nanosecond, 1},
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

	// Sanity: the client works before destruction.
	identifier, err := client.Identifier()
	require.NoError(t, err)
	require.Equal(t, "post-destroy-client", identifier)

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
