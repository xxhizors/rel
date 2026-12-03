package service

import (
	"context"
	"fmt"
	"regexp"

	"connectrpc.com/connect"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	pb "rel/contracts/gen/go/rel/gateway/v1"
	lpb "rel/contracts/gen/go/rel/learning/v1"
	"rel/pkg/log"
)

// LearnerHeader carries the reader's id from the app's server. Until accounts
// exist it is a random id the viewer keeps in a cookie, one per device.
const LearnerHeader = "x-rel-learner"

// learnerMetadata is how Learning receives the learner (gRPC metadata).
const learnerMetadata = "x-learner-id"

var reLearner = regexp.MustCompile(`^[A-Za-z0-9-]{16,64}$`)

// ParseLearner reads the learner header; anything that is not an id the
// viewer could have made counts as no learner.
func ParseLearner(header string) string {
	if reLearner.MatchString(header) {
		return header
	}
	return ""
}

type learnerKey struct{}

// WithLearner records the reader for the screens and calls made with ctx.
func WithLearner(ctx context.Context, learnerID string) context.Context {
	return context.WithValue(ctx, learnerKey{}, learnerID)
}

func learnerFrom(ctx context.Context) string {
	id, _ := ctx.Value(learnerKey{}).(string)
	return id
}

// asLearner is ctx with the learner set for a call to Learning.
func asLearner(ctx context.Context) context.Context {
	return metadata.AppendToOutgoingContext(ctx, learnerMetadata, learnerFrom(ctx))
}

// BaseLearning is the part of Learning the gateway calls. The generated
// LearningServiceClient satisfies it.
type BaseLearning interface {
	RecordProgress(ctx context.Context, in *lpb.RecordProgressRequest, opts ...grpc.CallOption) (*lpb.RecordProgressResponse, error)
	GetDeckStates(ctx context.Context, in *lpb.GetDeckStatesRequest, opts ...grpc.CallOption) (*lpb.GetDeckStatesResponse, error)
	GetTrackProgress(ctx context.Context, in *lpb.GetTrackProgressRequest, opts ...grpc.CallOption) (*lpb.GetTrackProgressResponse, error)
	ListInProgress(ctx context.Context, in *lpb.ListInProgressRequest, opts ...grpc.CallOption) (*lpb.ListInProgressResponse, error)
}

// ContinueLimit is how many decks the home "Continue reading" row shows.
const ContinueLimit = 6

// reading is the reader's state on every deck and track in the catalogue.
// Empty when the reader is unknown or Learning cannot be reached: screens
// then show everything unread rather than failing.
type reading struct {
	decks  map[string]*lpb.DeckState
	tracks map[string]*lpb.TrackProgress
}

func (s *ScreenService) reading(ctx context.Context, c *catalogue) *reading {
	r := &reading{decks: map[string]*lpb.DeckState{}, tracks: map[string]*lpb.TrackProgress{}}
	if s.learning == nil || learnerFrom(ctx) == "" {
		return r
	}
	ctx = asLearner(ctx)
	var deckIDs []string
	for _, d := range c.deckList {
		deckIDs = append(deckIDs, d.GetDeckId())
	}
	var tracks []*lpb.TrackDecks
	for _, t := range c.trackList {
		id := t.GetTrack().GetTrackId()
		tracks = append(tracks, &lpb.TrackDecks{TrackId: id, DeckIds: c.flatten(id, map[string]bool{})})
	}
	if len(deckIDs) > 0 {
		res, err := s.learning.GetDeckStates(ctx, &lpb.GetDeckStatesRequest{DeckIds: deckIDs})
		if err != nil {
			log.WarnWithContext(ctx, "gateway: deck states unavailable", zap.Error(err))
			return r
		}
		for _, st := range res.GetStates() {
			r.decks[st.GetDeckId()] = st
		}
	}
	if len(tracks) > 0 {
		res, err := s.learning.GetTrackProgress(ctx, &lpb.GetTrackProgressRequest{Tracks: tracks})
		if err != nil {
			log.WarnWithContext(ctx, "gateway: track progress unavailable", zap.Error(err))
			return r
		}
		for _, p := range res.GetTracks() {
			r.tracks[p.GetTrackId()] = p
		}
	}
	return r
}

// deck is how a deck thumbnail or step shows the reader's state; nil when
// they have not opened it.
func (r *reading) deck(deckID string) *pb.ReadState {
	st := r.decks[deckID]
	switch {
	case st == nil:
		return nil
	case st.GetRead():
		out := &pb.ReadState{Read: true, Label: "Read"}
		if st.GetOpen() {
			out.InProgress, out.Done, out.Total = true, st.GetCardsCompleted(), st.GetCardsTotal()
		}
		return out
	case st.GetOpen():
		label := "Started"
		if st.GetCardsCompleted() > 0 {
			label = fmt.Sprintf("%d of %d read", st.GetCardsCompleted(), st.GetCardsTotal())
		}
		return &pb.ReadState{InProgress: true, Done: st.GetCardsCompleted(), Total: st.GetCardsTotal(), Label: label}
	}
	return nil
}

// track is how a track shows the reader's state; nil when no deck in it has
// been opened.
func (r *reading) track(trackID string) *pb.ReadState {
	p := r.tracks[trackID]
	switch {
	case p == nil || p.GetDecksTotal() == 0:
		return nil
	case p.GetDecksRead() == p.GetDecksTotal():
		return &pb.ReadState{Read: true, Done: p.GetDecksRead(), Total: p.GetDecksTotal(), Label: "Read"}
	case p.GetDecksStarted() > 0:
		return &pb.ReadState{InProgress: true, Done: p.GetDecksRead(), Total: p.GetDecksTotal(),
			Label: fmt.Sprintf("%d of %d read", p.GetDecksRead(), p.GetDecksTotal())}
	}
	return nil
}

// startIndex is where the deck reader opens: the card the reader left off on
// in this version, or the first card.
func (s *ScreenService) startIndex(ctx context.Context, deckID string, version int32) int32 {
	if s.learning == nil || learnerFrom(ctx) == "" {
		return 0
	}
	res, err := s.learning.GetDeckStates(asLearner(ctx), &lpb.GetDeckStatesRequest{DeckIds: []string{deckID}})
	if err != nil {
		log.WarnWithContext(ctx, "gateway: deck state unavailable", zap.Error(err))
		return 0
	}
	for _, st := range res.GetStates() {
		if st.GetOpen() && st.GetDeckVersion() == version {
			return st.GetPosition()
		}
	}
	return 0
}

// continueShelf is home's first row: decks the reader can resume, most recent
// first, each opened in the track it belongs to. Nil when there are none.
func (s *ScreenService) continueShelf(ctx context.Context, c *catalogue, r *reading) *pb.Widget {
	if s.learning == nil || learnerFrom(ctx) == "" {
		return nil
	}
	res, err := s.learning.ListInProgress(asLearner(ctx), &lpb.ListInProgressRequest{Limit: ContinueLimit})
	if err != nil {
		log.WarnWithContext(ctx, "gateway: decks in progress unavailable", zap.Error(err))
		return nil
	}
	parent := c.parentTracks()
	var items []*pb.ShelfItem
	for _, st := range res.GetDecks() {
		d, ok := c.decks[st.GetDeckId()]
		if !ok {
			continue // no longer published
		}
		thumb := c.deckThumbnail(d, 0, parent[d.GetDeckId()], r)
		items = append(items, &pb.ShelfItem{Kind: &pb.ShelfItem_Deck{Deck: thumb}})
	}
	if len(items) == 0 {
		return nil
	}
	return shelf("continue", "Continue reading", items)
}

// ProgressService passes the reader's page turns to Learning. Errors are
// *connect.Error.
type ProgressService struct {
	learning BaseLearning
}

func NewProgressService(learning BaseLearning) *ProgressService {
	return &ProgressService{learning: learning}
}

func (s *ProgressService) RecordProgress(ctx context.Context, req *pb.RecordProgressRequest) error {
	if learnerFrom(ctx) == "" {
		return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("progress needs the reader (%s)", LearnerHeader))
	}
	if req.GetDeckId() == "" || req.GetDeckVersion() < 1 || req.GetCardId() == "" || len(req.GetCardIds()) == 0 {
		return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("progress needs the deck, its version, its cards and the card"))
	}
	_, err := s.learning.RecordProgress(asLearner(ctx), &lpb.RecordProgressRequest{
		DeckId: req.GetDeckId(), DeckVersion: req.GetDeckVersion(), CardIds: req.GetCardIds(),
		CardId: req.GetCardId(), SecondsOnCard: req.GetSecondsOnCard(), Finish: req.GetFinish(),
	})
	if err != nil {
		return fromKnowledge(err) // same gRPC → Connect code mapping
	}
	return nil
}
