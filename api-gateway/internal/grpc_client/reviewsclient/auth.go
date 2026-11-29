package reviewsclient

import (
	"context"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

const rpcTimeout = 5 * time.Second

func Authorize(token string) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, request, response any, connection *grpc.ClientConn, invoke grpc.UnaryInvoker, options ...grpc.CallOption) error {
		requestCtx, cancel := context.WithTimeout(ctx, rpcTimeout)
		defer cancel()

		requestCtx = metadata.AppendToOutgoingContext(requestCtx, "authorization", "Bearer "+token)

		return invoke(requestCtx, method, request, response, connection, options...)
	}
}
