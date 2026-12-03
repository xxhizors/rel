package domain

import "slices"

// DeckState is where a learner stands with one deck, worked out from all their
// sessions on it. It is never stored.
type DeckState struct {
	DeckID string
	// Read: some session reached Finish deck. Reading the deck again does not
	// make it unread.
	Read bool
	// Open is the session to resume: the latest session, when it is not
	// finished. Nil when there is nothing to resume.
	Open         *DeckSession
	LastActiveAt int64
}

// Started is true once the learner has opened the deck.
func (s *DeckState) Started() bool { return s.Read || s.Open != nil }

// ComputeDeckState works out a learner's state on one deck from their
// sessions on it, in any order. Sessions on other decks are ignored.
func ComputeDeckState(deckID string, sessions []*DeckSession) *DeckState {
	st := &DeckState{DeckID: deckID}
	var latest *DeckSession
	for _, s := range sessions {
		if s == nil || s.DeckID != deckID {
			continue
		}
		if s.IsFinished() {
			st.Read = true
		}
		st.LastActiveAt = max(st.LastActiveAt, s.LastActiveAt)
		if latest == nil || s.StartedAt > latest.StartedAt || (s.StartedAt == latest.StartedAt && s.LastActiveAt > latest.LastActiveAt) {
			latest = s
		}
	}
	if latest != nil && !latest.IsFinished() {
		st.Open = latest
	}
	return st
}

// ComputeDeckStates works out the state of each deck, in the order given.
func ComputeDeckStates(deckIDs []string, sessions []*DeckSession) []*DeckState {
	byDeck := map[string][]*DeckSession{}
	for _, s := range sessions {
		if s != nil {
			byDeck[s.DeckID] = append(byDeck[s.DeckID], s)
		}
	}
	out := make([]*DeckState, 0, len(deckIDs))
	for _, id := range slices.Compact(slices.Clone(deckIDs)) {
		out = append(out, ComputeDeckState(id, byDeck[id]))
	}
	return out
}
