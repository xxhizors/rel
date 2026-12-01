package domain

// Domain events published by the knowledge service. They are facts that have
// already happened; consumers must not assume anything else about the state.

// SubjectKind is what a version event is about.
type SubjectKind string

const (
	SubjectCard  SubjectKind = "card"
	SubjectDeck  SubjectKind = "deck"
	SubjectTrack SubjectKind = "track"
)

// VersionRef identifies one version of a card, deck or track.
type VersionRef struct {
	Kind    SubjectKind `json:"kind"`
	ID      string      `json:"id"`
	Version int         `json:"version"`
}

// VersionSubmitted: an author sent versions for review. For a deck submission,
// Versions holds the deck version first, then every new card version it
// introduces. RelationIDs are the relations reviewed with them.
type VersionSubmitted struct {
	Versions    []VersionRef `json:"versions"`
	RelationIDs []string     `json:"relationIds,omitempty"`
	AuthorID    string       `json:"authorId"`
	SubmittedAt int64        `json:"submittedAt"`
}

// CardVersionPublished: a card version was approved and published.
type CardVersionPublished struct {
	Card        CardRef `json:"card"`
	PublishedAt int64   `json:"publishedAt"`
}

// DeckVersionPublished: a deck version was approved and published.
type DeckVersionPublished struct {
	DeckID      string `json:"deckId"`
	Version     int    `json:"version"`
	PublishedAt int64  `json:"publishedAt"`
}

// TrackVersionPublished: a track version was approved and published.
type TrackVersionPublished struct {
	TrackID     string `json:"trackId"`
	Version     int    `json:"version"`
	PublishedAt int64  `json:"publishedAt"`
}
