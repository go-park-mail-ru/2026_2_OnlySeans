package testutil

import (
	"context"
	"net"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

// IntegrationGRPC starts a test server on an in-memory connection.
func IntegrationGRPC(t *testing.T, server *grpc.Server) *grpc.ClientConn {
	t.Helper()

	listener := bufconn.Listen(1 << 20)
	go func() { _ = server.Serve(listener) }()

	t.Cleanup(func() { server.Stop(); require.NoError(t, listener.Close()) })

	conn, err := grpc.NewClient("passthrough:///integration", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })

	return conn
}
