package handler

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"rel/knowledge/repository"
	"rel/pkg/lib"
)

// UserIDHeader is the gRPC metadata key carrying the caller's user id. The
// gateway sets it after authenticating the request; the knowledge service
// trusts it because only the gateway (and other internal services) can reach
// it.
const UserIDHeader = "x-user-id"

// requestContext builds the service context for a gRPC call, carrying the
// caller's user id when present.
func requestContext(ctx context.Context) lib.CustomContext {
	cctx := lib.NewCustomContext(ctx)
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if ids := md.Get(UserIDHeader); len(ids) > 0 && ids[0] != "" {
			cctx = cctx.WithUserID(ids[0])
		}
	}
	return cctx
}

// grpcCodes maps service error codes to gRPC status codes.
var grpcCodes = map[lib.ErrorCode]codes.Code{
	lib.ErrorCodeInvalidRequest:      codes.InvalidArgument,
	lib.ErrorCodeBadRequest:          codes.InvalidArgument,
	lib.ErrorCodeInvalidUser:         codes.Unauthenticated,
	lib.ErrorCodeUnauthorized:        codes.Unauthenticated,
	lib.ErrorCodeForbidden:           codes.PermissionDenied,
	lib.ErrorCodeNotFound:            codes.NotFound,
	lib.ErrorCodeUnprocessableEntity: codes.FailedPrecondition,
	lib.ErrorCodeTooManyRequests:     codes.ResourceExhausted,
	lib.ErrorCodeServiceUnavailable:  codes.Unavailable,
	repository.ErrCodeAlreadyExists:  codes.AlreadyExists,
}

// toStatus turns a service error into a gRPC status error. Unmapped codes
// (database, storage, graph, internal) become Internal.
func toStatus(cerr lib.CustomError) error {
	if cerr.IsEmpty() {
		return nil
	}
	code, ok := grpcCodes[cerr.Code]
	if !ok {
		code = codes.Internal
	}
	return status.Error(code, cerr.Error.Error())
}
