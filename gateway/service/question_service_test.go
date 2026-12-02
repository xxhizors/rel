package service

import (
	"context"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "rel/contracts/gen/go/rel/gateway/v1"
	rpb "rel/contracts/gen/go/rel/research/v1"
)

type fakeResearch struct {
	got *rpb.RecordQuestionRequest
	err error
}

func (f *fakeResearch) RecordQuestion(_ context.Context, in *rpb.RecordQuestionRequest, _ ...grpc.CallOption) (*rpb.RecordQuestionResponse, error) {
	f.got = in
	return &rpb.RecordQuestionResponse{}, f.err
}

func TestRecordQuestion(t *testing.T) {
	ok := func() *pb.RecordQuestionRequest {
		return &pb.RecordQuestionRequest{CardId: "c1", CardVersion: 2, DeckId: "d1", TrackId: "t1", Question: "  Why keys?  "}
	}
	r := &fakeResearch{}
	if err := NewQuestionService(r).RecordQuestion(context.Background(), ok()); err != nil {
		t.Fatal(err)
	}
	if r.got.GetText() != "Why keys?" || r.got.GetTrackId() != "t1" || r.got.GetCardVersion() != 2 {
		t.Fatalf("sent to research = %v", r.got)
	}

	tests := []struct {
		name   string
		change func(*pb.RecordQuestionRequest)
	}{
		{"empty", func(q *pb.RecordQuestionRequest) { q.Question = " " }},
		{"too long", func(q *pb.RecordQuestionRequest) { q.Question = strings.Repeat("a", MaxQuestionLength+1) }},
		{"no card", func(q *pb.RecordQuestionRequest) { q.CardId = "" }},
		{"no deck", func(q *pb.RecordQuestionRequest) { q.DeckId = "" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &fakeResearch{}
			q := ok()
			tt.change(q)
			err := NewQuestionService(r).RecordQuestion(context.Background(), q)
			if connect.CodeOf(err) != connect.CodeInvalidArgument || r.got != nil {
				t.Fatalf("refused before reaching research: %v", err)
			}
		})
	}

	down := &fakeResearch{err: status.Error(codes.Unavailable, "down")}
	if err := NewQuestionService(down).RecordQuestion(context.Background(), ok()); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Fatalf("code = %v", connect.CodeOf(err))
	}
}

func TestReaderOffersAsk(t *testing.T) {
	reader := get(t, sampleKnowledge(), ScreenDeck, map[string]string{ParamDeckID: "r2"}).GetWidgets()[0].GetDeckReader()
	if reader.GetAsk().GetLabel() == "" || reader.GetAsk().GetMaxLength() != MaxQuestionLength {
		t.Fatalf("ask = %+v", reader.GetAsk())
	}
}
