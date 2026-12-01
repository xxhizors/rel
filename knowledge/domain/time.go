package domain

import (
	"fmt"
	"strings"
)

// Estimated time is how long a reader is expected to spend on a card or a
// deck, across all its media. Each media template estimates its own time; a
// creator can override a card's estimate. The numbers below are first guesses,
// kept here so they can be tuned from how readers actually behave.
const (
	// ReadingWordsPerMinute is the pace for text read on screen.
	ReadingWordsPerMinute = 200
	// SpeakingWordsPerMinute is the pace for a transcript when a video or
	// audio has no duration.
	SpeakingWordsPerMinute = 150
	ImageLookSeconds       = 10
	DiagramStudySeconds    = 20
	InteractiveSeconds     = 60
	// MaxTimeOverrideSeconds bounds a creator's override (cards are meant to
	// take 1-2 minutes; this catches typos, not long cards).
	MaxTimeOverrideSeconds = 30 * 60
)

// EstimatedSeconds is the item's estimated time (0 if malformed).
func (m *MediaItem) EstimatedSeconds() int {
	t, err := m.template()
	if err != nil {
		return 0
	}
	return t.estimatedSeconds()
}

// EstimatedSeconds is the card's estimated time: the creator's override when
// set, otherwise the sum of its media items' estimates.
func (v *CardVersion) EstimatedSeconds() int {
	if v.TimeOverrideSeconds > 0 {
		return v.TimeOverrideSeconds
	}
	total := 0
	for _, m := range v.MediaItems {
		if m != nil {
			total += m.EstimatedSeconds()
		}
	}
	return total
}

// EstimatedMinutes is a deck's estimated time: the sum of its cards' times,
// rounded up to whole minutes, and at least one minute for a deck with cards.
func EstimatedMinutes(cards []*CardVersion) int {
	seconds := 0
	for _, c := range cards {
		if c != nil {
			seconds += c.EstimatedSeconds()
		}
	}
	minutes := (seconds + 59) / 60
	if minutes == 0 && len(cards) > 0 {
		minutes = 1
	}
	return minutes
}

func validateTimeOverride(seconds int) error {
	if seconds < 0 || seconds > MaxTimeOverrideSeconds {
		return fmt.Errorf("time override must be between 0 (not set) and %d seconds, got %d", MaxTimeOverrideSeconds, seconds)
	}
	return nil
}

// wordSeconds is the time to get through text at wordsPerMinute, rounded up.
func wordSeconds(text string, wordsPerMinute int) int {
	words := len(strings.Fields(text))
	return (words*60 + wordsPerMinute - 1) / wordsPerMinute
}
