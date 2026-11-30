package domain

// Domain events published by the learning service.

// CardCompleted: a learner completed a card in a deck session.
type CardCompleted struct {
	SessionID     string `json:"sessionId"`
	LearnerID     string `json:"learnerId"`
	DeckID        string `json:"deckId"`
	DeckVersion   int    `json:"deckVersion"`
	CardID        string `json:"cardId"`
	SecondsOnCard int64  `json:"secondsOnCard"`
	CompletedAt   int64  `json:"completedAt"`
}

// DeckFinished: a learner pressed Finish deck.
type DeckFinished struct {
	SessionID      string `json:"sessionId"`
	LearnerID      string `json:"learnerId"`
	DeckID         string `json:"deckId"`
	DeckVersion    int    `json:"deckVersion"`
	CardsCompleted int    `json:"cardsCompleted"`
	CardsTotal     int    `json:"cardsTotal"`
	FinishedAt     int64  `json:"finishedAt"`
}
