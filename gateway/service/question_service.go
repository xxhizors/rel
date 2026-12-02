package service

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"connectrpc.com/connect"
	"google.golang.org/grpc"

	pb "rel/contracts/gen/go/rel/gateway/v1"
	rpb "rel/contracts/gen/go/rel/research/v1"
)

// MaxQuestionLength matches Research's limit, so readers get the error here.
const MaxQuestionLength = 500

// BaseQuestionRecorder is the part of Research the gateway calls. The
// generated ResearchServiceClient satisfies it.
type BaseQuestionRecorder interface {
	RecordQuestion(ctx context.Context, in *rpb.RecordQuestionRequest, opts ...grpc.CallOption) (*rpb.RecordQuestionResponse, error)
}

// QuestionService passes readers' questions to Research. Errors are
// *connect.Error.
type QuestionService struct {
	research BaseQuestionRecorder
}

func NewQuestionService(research BaseQuestionRecorder) *QuestionService {
	return &QuestionService{research: research}
}

func (s *QuestionService) RecordQuestion(ctx context.Context, req *pb.RecordQuestionRequest) error {
	text := strings.TrimSpace(req.GetQuestion())
	switch {
	case req.GetCardId() == "" || req.GetCardVersion() < 1 || req.GetDeckId() == "":
		return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("a question needs the card, its version and the deck"))
	case text == "":
		return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("the question is empty"))
	case utf8.RuneCountInString(text) > MaxQuestionLength:
		return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("a question can be at most %d characters", MaxQuestionLength))
	}
	_, err := s.research.RecordQuestion(ctx, &rpb.RecordQuestionRequest{
		CardId: req.GetCardId(), CardVersion: req.GetCardVersion(), DeckId: req.GetDeckId(),
		TrackId: req.GetTrackId(), Text: text,
	})
	if err != nil {
		return fromKnowledge(err) // same gRPC → Connect code mapping
	}
	return nil
}

// askConfig is the reader's Ask wording. Server-side, so it can change
// without an app release.
func askConfig() *pb.AskConfig {
	return &pb.AskConfig{
		Label:       "Ask about this card",
		Placeholder: "What is unclear?",
		ShareLabel:  "Ask in my AI app",
		ShareIntro:  "I'm learning with REL and have a question about this card.",
		Thanks:      "Your question is saved. It helps us make this deck clearer.",
		MaxLength:   MaxQuestionLength,
	}
}
