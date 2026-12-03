// Package handler serves the gateway's ReaderService over Connect (HTTP/1.1
// and HTTP/2, Connect, gRPC and gRPC-Web protocols).
package handler

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"connectrpc.com/connect"

	pb "rel/contracts/gen/go/rel/gateway/v1"
	"rel/contracts/gen/go/rel/gateway/v1/gatewayv1connect"
	"rel/gateway/service"
)

// BaseQuestionService records readers' questions. Errors are *connect.Error.
type BaseQuestionService interface {
	RecordQuestion(ctx context.Context, req *pb.RecordQuestionRequest) error
}

// BaseProgressService records the reader's page turns. Errors are
// *connect.Error.
type BaseProgressService interface {
	RecordProgress(ctx context.Context, req *pb.RecordProgressRequest) error
}

type ReaderHandler struct {
	screens   service.BaseScreenService
	questions BaseQuestionService
	progress  BaseProgressService
}

var _ gatewayv1connect.ReaderServiceHandler = (*ReaderHandler)(nil)

func NewReaderHandler(screens service.BaseScreenService, questions BaseQuestionService, progress BaseProgressService) *ReaderHandler {
	return &ReaderHandler{screens: screens, questions: questions, progress: progress}
}

// withLearner reads the reader from the request (see service.LearnerHeader).
func withLearner(ctx context.Context, h http.Header) context.Context {
	return service.WithLearner(ctx, service.ParseLearner(h.Get(service.LearnerHeader)))
}

func (h *ReaderHandler) RecordProgress(ctx context.Context, req *connect.Request[pb.RecordProgressRequest]) (*connect.Response[pb.RecordProgressResponse], error) {
	if err := h.progress.RecordProgress(withLearner(ctx, req.Header()), req.Msg); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.RecordProgressResponse{}), nil
}

func (h *ReaderHandler) RecordQuestion(ctx context.Context, req *connect.Request[pb.RecordQuestionRequest]) (*connect.Response[pb.RecordQuestionResponse], error) {
	if err := h.questions.RecordQuestion(ctx, req.Msg); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.RecordQuestionResponse{}), nil
}

func (h *ReaderHandler) GetScreen(ctx context.Context, req *connect.Request[pb.GetScreenRequest]) (*connect.Response[pb.GetScreenResponse], error) {
	client := service.ParseClient(req.Header().Get(service.ClientHeader))
	screen, err := h.screens.GetScreen(withLearner(ctx, req.Header()), client, req.Msg.GetName(), req.Msg.GetParams())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetScreenResponse{Screen: screen}), nil
}

// NewHTTPHandler mounts ReaderService and wraps it with CORS for the apps'
// origins.
func NewHTTPHandler(h *ReaderHandler, allowedOrigins []string) http.Handler {
	mux := http.NewServeMux()
	path, handler := gatewayv1connect.NewReaderServiceHandler(h)
	mux.Handle(path, handler)
	return withCORS(mux, allowedOrigins)
}

// Headers browsers may send and read on Connect, gRPC-Web and our own calls.
var (
	corsAllowHeaders = []string{
		"Content-Type", "Connect-Protocol-Version", "Connect-Timeout-Ms",
		"Grpc-Timeout", "X-Grpc-Web", "X-User-Agent", service.ClientHeader, service.LearnerHeader,
	}
	corsExposeHeaders = []string{"Grpc-Status", "Grpc-Message", "Grpc-Status-Details-Bin"}
)

func withCORS(next http.Handler, allowedOrigins []string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && slices.Contains(allowedOrigins, origin) {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Add("Vary", "Origin")
			h.Set("Access-Control-Expose-Headers", strings.Join(corsExposeHeaders, ", "))
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				h.Set("Access-Control-Allow-Methods", "GET, POST")
				h.Set("Access-Control-Allow-Headers", strings.Join(corsAllowHeaders, ", "))
				h.Set("Access-Control-Max-Age", "7200")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
