// Package handler serves Learning over gRPC.
package handler

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pb "rel/contracts/gen/go/rel/learning/v1"
	"rel/learning/domain"
	"rel/learning/service"
)

// LearnerHeader is the gRPC metadata key carrying the learner, set by the
// gateway. Only internal callers reach this service, so it is trusted.
const LearnerHeader = "x-learner-id"

// BaseProgressService is what the handler needs from the progress use cases.
type BaseProgressService interface {
	RecordProgress(ctx context.Context, learnerID string, req *service.RecordProgressRequest) (*domain.DeckState, error)
	DeckStates(ctx context.Context, learnerID string, deckIDs []string) ([]*domain.DeckState, error)
	TrackProgress(ctx context.Context, learnerID string, tracks []service.TrackDecks) ([]*domain.TrackProgress, error)
	InProgress(ctx context.Context, learnerID string, limit int) ([]*domain.DeckState, error)
}

type LearningHandler struct {
	pb.UnimplementedLearningServiceServer
	progress BaseProgressService
}

func NewLearningHandler(progress BaseProgressService) *LearningHandler {
	return &LearningHandler{progress: progress}
}

func learner(ctx context.Context) string {
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if v := md.Get(LearnerHeader); len(v) > 0 {
			return v[0]
		}
	}
	return ""
}

func (h *LearningHandler) RecordProgress(ctx context.Context, req *pb.RecordProgressRequest) (*pb.RecordProgressResponse, error) {
	st, err := h.progress.RecordProgress(ctx, learner(ctx), &service.RecordProgressRequest{
		DeckID: req.GetDeckId(), DeckVersion: int(req.GetDeckVersion()), CardIDs: req.GetCardIds(),
		CardID: req.GetCardId(), SecondsOnCard: req.GetSecondsOnCard(), Finish: req.GetFinish(),
	})
	if err != nil {
		return nil, toStatus(err)
	}
	return &pb.RecordProgressResponse{State: deckStateToPB(st)}, nil
}

func (h *LearningHandler) GetDeckStates(ctx context.Context, req *pb.GetDeckStatesRequest) (*pb.GetDeckStatesResponse, error) {
	sts, err := h.progress.DeckStates(ctx, learner(ctx), req.GetDeckIds())
	if err != nil {
		return nil, toStatus(err)
	}
	return &pb.GetDeckStatesResponse{States: deckStatesToPB(sts)}, nil
}

func (h *LearningHandler) GetTrackProgress(ctx context.Context, req *pb.GetTrackProgressRequest) (*pb.GetTrackProgressResponse, error) {
	in := make([]service.TrackDecks, len(req.GetTracks()))
	for i, t := range req.GetTracks() {
		in[i] = service.TrackDecks{TrackID: t.GetTrackId(), DeckIDs: t.GetDeckIds()}
	}
	ps, err := h.progress.TrackProgress(ctx, learner(ctx), in)
	if err != nil {
		return nil, toStatus(err)
	}
	out := make([]*pb.TrackProgress, len(ps))
	for i, p := range ps {
		out[i] = &pb.TrackProgress{
			TrackId: p.TrackID, DecksRead: int32(p.DecksFinished), DecksTotal: int32(p.DecksTotal),
			DecksStarted: int32(p.DecksStarted), NextDeckId: p.NextDeckID,
		}
	}
	return &pb.GetTrackProgressResponse{Tracks: out}, nil
}

func (h *LearningHandler) ListInProgress(ctx context.Context, req *pb.ListInProgressRequest) (*pb.ListInProgressResponse, error) {
	sts, err := h.progress.InProgress(ctx, learner(ctx), int(req.GetLimit()))
	if err != nil {
		return nil, toStatus(err)
	}
	return &pb.ListInProgressResponse{Decks: deckStatesToPB(sts)}, nil
}

func deckStatesToPB(sts []*domain.DeckState) []*pb.DeckState {
	out := make([]*pb.DeckState, len(sts))
	for i, st := range sts {
		out[i] = deckStateToPB(st)
	}
	return out
}

func deckStateToPB(st *domain.DeckState) *pb.DeckState {
	out := &pb.DeckState{DeckId: st.DeckID, Read: st.Read, LastActiveAt: st.LastActiveAt}
	if o := st.Open; o != nil {
		out.Open = true
		out.DeckVersion = int32(o.DeckVersion)
		out.Position = int32(o.Position)
		out.CardsCompleted = int32(o.CompletedCount())
		out.CardsTotal = int32(len(o.CardIDs))
	}
	return out
}

// toStatus maps input errors to InvalidArgument and everything else to
// Internal, without leaking storage details.
func toStatus(err error) error {
	if errors.Is(err, service.ErrInvalid) {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	return status.Error(codes.Internal, "learning: storage error")
}
