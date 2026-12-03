// Package service holds Learning's use cases.
package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"rel/learning/domain"
	"rel/learning/repository"
)

// ErrInvalid marks a request the caller must fix; anything else is internal.
var ErrInvalid = errors.New("invalid request")

// maxSecondsOnCard caps the time one page turn may add: a tab left open on a
// card overnight is not an hour of reading.
const maxSecondsOnCard = 15 * 60

func invalid(err error) error { return fmt.Errorf("%w: %v", ErrInvalid, err) }

// RecordProgressRequest: the learner is now on CardID of a deck version.
type RecordProgressRequest struct {
	DeckID        string
	DeckVersion   int
	CardIDs       []string
	CardID        string
	SecondsOnCard int64
	Finish        bool
}

// TrackDecks is a track and its decks in reading order (nested tracks
// flattened by the caller).
type TrackDecks struct {
	TrackID string
	DeckIDs []string
}

// ProgressService records what learners read and works out read states.
type ProgressService struct {
	sessions repository.BaseDeckSessionRepository
	now      func() time.Time
	newID    func() string
}

func NewProgressService(sessions repository.BaseDeckSessionRepository, now func() time.Time, newID func() string) *ProgressService {
	return &ProgressService{sessions: sessions, now: now, newID: newID}
}

// RecordProgress moves the learner's open reading of the deck to CardID,
// starting a reading when there is none (or the open one is on another
// version). Moving to the next card completes the card left; any other move
// is a jump that completes nothing. With Finish, CardID must be the last card.
func (s *ProgressService) RecordProgress(ctx context.Context, learnerID string, req *RecordProgressRequest) (*domain.DeckState, error) {
	if learnerID == "" {
		return nil, invalid(errors.New("learner id is required"))
	}
	pos := slices.Index(req.CardIDs, req.CardID)
	if pos < 0 {
		return nil, invalid(fmt.Errorf("card %q is not in deck %s", req.CardID, req.DeckID))
	}
	secs := min(max(req.SecondsOnCard, 0), maxSecondsOnCard)
	now := s.now().Unix()

	all, err := s.sessions.List(ctx, learnerID, []string{req.DeckID})
	if err != nil {
		return nil, err
	}
	sess := domain.ComputeDeckState(req.DeckID, all).Open
	if sess == nil || sess.DeckVersion != req.DeckVersion || !slices.Equal(sess.CardIDs, req.CardIDs) {
		// Readers always see the latest published version, so a reading on an
		// older one is left as it is and a new one starts.
		if sess, err = domain.StartSession(s.newID(), learnerID, req.DeckID, req.DeckVersion, req.CardIDs, now); err != nil {
			return nil, invalid(err)
		}
		secs = 0 // time on a card of another reading does not carry over
	}

	switch {
	case req.Finish && pos != len(sess.CardIDs)-1:
		return nil, invalid(fmt.Errorf("deck %s: Finish deck is only on the last card", req.DeckID))
	case req.Finish && sess.Position != pos:
		// Finishing straight from a jump: arrive on the last card, then finish.
		if sess, err = domain.JumpTo(sess, pos, secs, now); err == nil {
			sess, err = domain.Finish(sess, 0, now)
		}
	case req.Finish:
		sess, err = domain.Finish(sess, secs, now)
	case pos == sess.Position+1:
		sess, err = domain.MoveForward(sess, secs, now)
	default:
		sess, err = domain.JumpTo(sess, pos, secs, now)
	}
	if err != nil {
		return nil, invalid(err)
	}
	if err := s.sessions.Save(ctx, sess); err != nil {
		return nil, err
	}
	saved := []*domain.DeckSession{sess}
	for _, x := range all {
		if x.ID != sess.ID {
			saved = append(saved, x)
		}
	}
	return domain.ComputeDeckState(req.DeckID, saved), nil
}

// DeckStates returns the learner's state on each deck, in the order given.
func (s *ProgressService) DeckStates(ctx context.Context, learnerID string, deckIDs []string) ([]*domain.DeckState, error) {
	if learnerID == "" || len(deckIDs) == 0 {
		return domain.ComputeDeckStates(deckIDs, nil), nil
	}
	all, err := s.sessions.List(ctx, learnerID, deckIDs)
	if err != nil {
		return nil, err
	}
	return domain.ComputeDeckStates(deckIDs, all), nil
}

// TrackProgress returns the learner's progress on each track.
func (s *ProgressService) TrackProgress(ctx context.Context, learnerID string, tracks []TrackDecks) ([]*domain.TrackProgress, error) {
	var ids []string
	for _, t := range tracks {
		ids = append(ids, t.DeckIDs...)
	}
	read, started := map[string]bool{}, map[string]bool{}
	if learnerID != "" && len(ids) > 0 {
		all, err := s.sessions.List(ctx, learnerID, ids)
		if err != nil {
			return nil, err
		}
		for _, st := range domain.ComputeDeckStates(ids, all) {
			read[st.DeckID], started[st.DeckID] = st.Read, st.Started()
		}
	}
	progress := make([]*domain.TrackProgress, len(tracks))
	for i, t := range tracks {
		progress[i] = domain.ComputeTrackProgress(t.TrackID, t.DeckIDs, read, started)
	}
	return progress, nil
}

// InProgress returns decks the learner can resume, most recently read first.
func (s *ProgressService) InProgress(ctx context.Context, learnerID string, limit int) ([]*domain.DeckState, error) {
	if learnerID == "" {
		return nil, nil
	}
	all, err := s.sessions.List(ctx, learnerID, nil)
	if err != nil {
		return nil, err
	}
	var decks []string
	for _, x := range all {
		decks = append(decks, x.DeckID)
	}
	slices.Sort(decks)
	var out []*domain.DeckState
	for _, st := range domain.ComputeDeckStates(slices.Compact(decks), all) {
		if st.Open != nil {
			out = append(out, st)
		}
	}
	slices.SortStableFunc(out, func(a, b *domain.DeckState) int { return int(b.LastActiveAt - a.LastActiveAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
