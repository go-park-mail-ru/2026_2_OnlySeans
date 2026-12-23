package grpcutil

import (
	"context"
	"crypto/rand"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
)

const requestHandledMessage = "gRPC request handled"

const RequestIDMetadataKey = "x-request-id"

func validRequestID(id string) bool {
	if len(id) == 0 || len(id) > 128 {
		return false
	}

	for _, c := range id {
		allowed := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.'
		if !allowed {
			return false
		}
	}

	return true
}

func UnaryClientRequestID(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	id := logger.RequestID(ctx)
	if !validRequestID(id) {
		id = rand.Text()
	}

	md, ok := metadata.FromOutgoingContext(ctx)
	if !ok {
		md = metadata.MD{}
	} else {
		md = md.Copy()
	}

	md.Set(RequestIDMetadataKey, id)

	return invoker(metadata.NewOutgoingContext(ctx, md), method, req, reply, cc, opts...)
}

func UnaryServerRequestID(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	values := metadata.ValueFromIncomingContext(ctx, RequestIDMetadataKey)

	id := ""
	if len(values) == 1 && validRequestID(values[0]) {
		id = values[0]
	}

	if id == "" {
		id = rand.Text()
	}

	return handler(logger.ContextWithRequestID(ctx, id), req)
}

func ErrorFields(err error) map[string]any {
	fields := map[string]any{
		logger.FieldErrorType: fmt.Sprintf("%T", err),
	}
	if st, ok := status.FromError(err); ok {
		fields[logger.FieldGRPCCode] = st.Code().String()
		fields[logger.FieldError] = "RPC failed: " + st.Code().String()
	} else if err != nil {
		fields[logger.FieldError] = err.Error()
	}

	return fields
}

func UnaryServerLogging(service string, appLogger logger.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		started := time.Now()

		response, err := handler(ctx, req)
		if appLogger == nil {
			return response, err
		}

		code := status.Code(err)

		fields := map[string]any{
			logger.FieldService:    service,
			logger.FieldMethod:     info.FullMethod,
			logger.FieldGRPCCode:   code.String(),
			logger.FieldDurationMs: float64(time.Since(started).Microseconds()) / 1000,
		}
		switch code {
		case codes.OK:
			appLogger.InfoContext(ctx, requestHandledMessage, fields)
		case codes.NotFound, codes.Canceled:
			appLogger.DebugContext(ctx, requestHandledMessage, fields)
		case codes.InvalidArgument, codes.AlreadyExists, codes.PermissionDenied, codes.Unauthenticated, codes.FailedPrecondition, codes.OutOfRange:
			appLogger.WarnContext(ctx, requestHandledMessage, fields)
		default:
			appLogger.ErrorContext(ctx, requestHandledMessage, fields)
		}

		return response, err
	}
}
