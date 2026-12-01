package grpcclient

import (
	"context"
	"dating-app/services/matching/internal/requestctx"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func RequestIDInterceptor(
	ctx context.Context,
	method string,
	req, reply any,
	conn *grpc.ClientConn,
	invoke grpc.UnaryInvoker,
	opts ...grpc.CallOption,
) error {

	if id := requestctx.RequestIDFromContext(ctx); id != "" {

		md, _ := metadata.FromOutgoingContext(ctx)
		md = md.Copy()
		md.Set(requestctx.MetadataKey, id)

		ctx = metadata.NewOutgoingContext(ctx, md)
	}

	return invoke(ctx, method, req, reply, conn, opts...)
}
