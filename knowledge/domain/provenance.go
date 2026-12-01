package domain

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Limits that keep provenance small and readable.
const (
	MaxCitationExcerpt    = 500  // characters
	MaxGenerationKeys     = 20   // metadata entries
	MaxGenerationKeyLen   = 64   // characters
	MaxGenerationValueLen = 1024 // characters
)

// Provenance says where a card version's content came from. Both parts are
// optional.
type Provenance struct {
	// Citations link the content to locations in sources. Never required.
	Citations []*Citation `json:"citations,omitempty" bson:"citations,omitempty"`
	// Generation says whether the content was created by a person or by AI;
	// nil means nothing is recorded (treated as created by a person).
	Generation *Generation `json:"generation,omitempty" bson:"generation,omitempty"`
}

// Citation links content to a location in a source.
type Citation struct {
	// SourceID is Research's source id; Knowledge treats it as opaque.
	SourceID string `json:"sourceId,omitempty" bson:"sourceId,omitempty"`
	// SourceTitle is copied for display, so readers need not call Research.
	SourceTitle string `json:"sourceTitle,omitempty" bson:"sourceTitle,omitempty"`
	SourceURL   string `json:"sourceUrl,omitempty" bson:"sourceUrl,omitempty"`
	// Locator is where in the source: a section, paragraph, timestamp or URL
	// fragment.
	Locator string `json:"locator,omitempty" bson:"locator,omitempty"`
	// Excerpt is an optional short quote the content relies on.
	Excerpt string `json:"excerpt,omitempty" bson:"excerpt,omitempty"`
}

// Validate checks a citation is usable: it identifies a source (by id or
// URL), says where in it, and keeps the excerpt short.
func (c *Citation) Validate() error {
	if strings.TrimSpace(c.SourceID) == "" && strings.TrimSpace(c.SourceURL) == "" {
		return fmt.Errorf("citation: a source id or source url is required")
	}
	if strings.TrimSpace(c.Locator) == "" {
		return fmt.Errorf("citation: a locator is required")
	}
	if n := utf8.RuneCountInString(c.Excerpt); n > MaxCitationExcerpt {
		return fmt.Errorf("citation: excerpt is %d characters, at most %d allowed", n, MaxCitationExcerpt)
	}
	return nil
}

// Generation says how content was created. Auto is true when AI created it
// and false when a person did; it stays true after a person edits an AI
// draft. Everything else about the generation lives in Metadata, which
// Knowledge never reads. Conventional keys: "model", "specVersion",
// "proposalId", "jobId".
type Generation struct {
	Auto     bool              `json:"auto" bson:"auto"`
	Metadata map[string]string `json:"metadata,omitempty" bson:"metadata,omitempty"`
}

// Validate keeps metadata within its limits. A nil generation is valid.
func (g *Generation) Validate() error {
	if g == nil {
		return nil
	}
	if len(g.Metadata) > MaxGenerationKeys {
		return fmt.Errorf("generation: %d metadata entries, at most %d allowed", len(g.Metadata), MaxGenerationKeys)
	}
	for k, v := range g.Metadata {
		if strings.TrimSpace(k) == "" {
			return fmt.Errorf("generation: metadata key is empty")
		}
		if n := utf8.RuneCountInString(k); n > MaxGenerationKeyLen {
			return fmt.Errorf("generation: metadata key %q is %d characters, at most %d allowed", k, n, MaxGenerationKeyLen)
		}
		if n := utf8.RuneCountInString(v); n > MaxGenerationValueLen {
			return fmt.Errorf("generation: metadata %q is %d characters, at most %d allowed", k, n, MaxGenerationValueLen)
		}
	}
	return nil
}

// validateDraft checks what a draft must satisfy: generation metadata within
// limits. Citations may still be incomplete while drafting. A nil provenance
// is valid.
func (p *Provenance) validateDraft() error {
	if p == nil {
		return nil
	}
	return p.Generation.Validate()
}

// validate checks provenance is ready for review: everything validateDraft
// checks, plus every citation is usable.
func (p *Provenance) validate() error {
	if p == nil {
		return nil
	}
	if err := p.validateDraft(); err != nil {
		return err
	}
	for i, c := range p.Citations {
		if c == nil {
			return fmt.Errorf("citation %d is missing", i)
		}
		if err := c.Validate(); err != nil {
			return fmt.Errorf("citation %d: %w", i, err)
		}
	}
	return nil
}
