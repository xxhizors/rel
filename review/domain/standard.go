package domain

import (
	"errors"
	"fmt"
	"strings"
)

// ChecklistItem is one rule a reviewer checks content against, e.g. "every
// claim has a primary source" or "no teasers or padding".
type ChecklistItem struct {
	ID   string `json:"id" bson:"id"`
	Text string `json:"text" bson:"text"`
}

// ReviewStandard is the written checklist reviewers apply. It is versioned so a
// decision always records which version it was made against.
type ReviewStandard struct {
	Version int              `json:"version" bson:"version"`
	Items   []*ChecklistItem `json:"items" bson:"items"`
}

func (s *ReviewStandard) Validate() error {
	if s.Version < 1 {
		return errors.New("review standard: version must be >= 1")
	}
	if len(s.Items) == 0 {
		return fmt.Errorf("review standard v%d: at least one item is required", s.Version)
	}
	seen := make(map[string]bool, len(s.Items))
	for i, it := range s.Items {
		if it == nil {
			return fmt.Errorf("review standard v%d: item %d is missing", s.Version, i)
		}
		if it.ID == "" {
			return fmt.Errorf("review standard v%d: item id is required", s.Version)
		}
		if strings.TrimSpace(it.Text) == "" {
			return fmt.Errorf("review standard v%d: item %s text is required", s.Version, it.ID)
		}
		if seen[it.ID] {
			return fmt.Errorf("review standard v%d: item %s appears more than once", s.Version, it.ID)
		}
		seen[it.ID] = true
	}
	return nil
}
