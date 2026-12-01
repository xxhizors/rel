package domain

import (
	"errors"
	"fmt"
)

// Tag is a label from the fixed, reviewed tag list. Cards and decks carry tags
// by slug.
type Tag struct {
	Slug string `json:"slug" bson:"slug"`
	Name string `json:"name" bson:"name"`
}

func (t *Tag) Validate() error {
	if t.Slug == "" {
		return errors.New("tag: slug is required")
	}
	if t.Name == "" {
		return fmt.Errorf("tag %s: name is required", t.Slug)
	}
	return nil
}

// ValidateTags checks that every slug is on the tag list and none repeats.
func ValidateTags(slugs []string, tagList map[string]*Tag) error {
	seen := make(map[string]bool, len(slugs))
	for _, s := range slugs {
		if _, ok := tagList[s]; !ok {
			return fmt.Errorf("tag %q is not on the tag list", s)
		}
		if seen[s] {
			return fmt.Errorf("tag %q is repeated", s)
		}
		seen[s] = true
	}
	return nil
}
