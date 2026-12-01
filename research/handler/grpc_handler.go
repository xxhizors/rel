// Package handler serves Research over gRPC.
package handler

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "rel/contracts/gen/go/rel/research/v1"
	"rel/research/domain"
	"rel/research/service"
)

// BaseQuestionService is what the handler needs from the question use cases.
type BaseQuestionService interface {
	RecordQuestion(ctx context.Context, req *service.RecordQuestionRequest) (*domain.Question, error)
	ListQuestions(ctx context.Context, deckID string) ([]*domain.Question, error)
}

type ResearchHandler struct {
	pb.UnimplementedResearchServiceServer
	questions BaseQuestionService
}

func NewResearchHandler(questions BaseQuestionService) *ResearchHandler {
	return &ResearchHandler{questions: questions}
}

func (h *ResearchHandler) RecordQuestion(ctx context.Context, req *pb.RecordQuestionRequest) (*pb.RecordQuestionResponse, error) {
	q, err := h.questions.RecordQuestion(ctx, &service.RecordQuestionRequest{
		CardID: req.GetCardId(), CardVersion: int(req.GetCardVersion()),
		DeckID: req.GetDeckId(), TrackID: req.GetTrackId(), Text: req.GetText(),
	})
	if err != nil {
		return nil, toStatus(err)
	}
	return &pb.RecordQuestionResponse{Question: questionToPB(q)}, nil
}

func (h *ResearchHandler) ListQuestions(ctx context.Context, req *pb.ListQuestionsRequest) (*pb.ListQuestionsResponse, error) {
	qs, err := h.questions.ListQuestions(ctx, req.GetDeckId())
	if err != nil {
		return nil, toStatus(err)
	}
	out := make([]*pb.Question, len(qs))
	for i, q := range qs {
		out[i] = questionToPB(q)
	}
	return &pb.ListQuestionsResponse{Questions: out}, nil
}

func questionToPB(q *domain.Question) *pb.Question {
	return &pb.Question{
		Id: q.ID, CardId: q.CardID, CardVersion: int32(q.CardVersion), DeckId: q.DeckID,
		TrackId: q.TrackID, Text: q.Text, CreatedAt: q.CreatedAt,
	}
}

// toStatus maps input errors to InvalidArgument and everything else to
// Internal, without leaking storage details.
func toStatus(err error) error {
	if errors.Is(err, domain.ErrInvalid) {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	return status.Error(codes.Internal, "research: storage error")
}
