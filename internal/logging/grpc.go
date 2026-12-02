package logging

import (
	"context"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

const grpcRequestIDMetadata = "x-request-id"

// UnaryClientRequestIDInterceptor передаёт request_id из HTTP-контекста в исходящий gRPC-вызов.
func UnaryClientRequestIDInterceptor(ctx context.Context, method string, req, reply any, connection *grpc.ClientConn, invoke grpc.UnaryInvoker, options ...grpc.CallOption) error {
	if requestID := RequestID(ctx); requestID != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, grpcRequestIDMetadata, requestID)
	}
	startedAt := time.Now()
	err := invoke(ctx, method, req, reply, connection, options...)
	logGRPCCompletion(ctx, "gRPC client request completed", method, startedAt, err)
	return err
}

// UnaryServerRequestIDInterceptor восстанавливает request_id для gRPC usecase и зависимостей.
func UnaryServerRequestIDInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	if metadataValues, ok := metadata.FromIncomingContext(ctx); ok {
		if values := metadataValues.Get(grpcRequestIDMetadata); len(values) > 0 && values[0] != "" {
			ctx = WithRequestID(ctx, values[0])
		}
	}
	startedAt := time.Now()
	response, err := handler(ctx, req)
	logGRPCCompletion(ctx, "gRPC server request completed", info.FullMethod, startedAt, err)
	return response, err
}

func logGRPCCompletion(ctx context.Context, message, method string, startedAt time.Time, err error) {
	fields := []zap.Field{
		zap.String("grpc_method", method),
		zap.Duration("duration", time.Since(startedAt)),
	}
	logger := LoggerWithContext(ctx)
	if err != nil {
		logger.Error(message, append(fields, zap.Error(err))...)
		return
	}
	logger.Debug(message, fields...)
}
