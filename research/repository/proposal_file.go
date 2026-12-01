// Package repository stores Research data. Proposals live in YAML files for
// now; a MongoDB repository follows with relify jobs.
package repository

import (
	"bytes"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"

	"rel/research/domain"
)

// LoadProposalFile reads a proposal. Unknown fields are an error, so a typo in
// a hand-edited proposal never silently drops content.
func LoadProposalFile(path string) (*domain.Proposal, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	p := &domain.Proposal{}
	if err := dec.Decode(p); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	pendingByDefault(p)
	return p, nil
}

// pendingByDefault fills in the status the file left out: a new proposal is
// all pending until the creator decides, and writing that on every item is
// noise.
func pendingByDefault(p *domain.Proposal) {
	set := func(s *domain.ItemStatus) {
		if *s == "" {
			*s = domain.ItemPending
		}
	}
	for _, x := range p.Tags {
		set(&x.Status)
	}
	for _, x := range p.Cards {
		set(&x.Status)
	}
	for _, x := range p.Relations {
		set(&x.Status)
	}
	for _, x := range p.Decks {
		set(&x.Status)
	}
	for _, x := range p.Tracks {
		set(&x.Status)
	}
}

// SaveProposalFile writes a proposal, e.g. after applying it, so the Knowledge
// ids are kept and a later apply continues instead of duplicating.
func SaveProposalFile(path string, p *domain.Proposal) error {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(p); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
