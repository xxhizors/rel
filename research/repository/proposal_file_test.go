package repository

import (
	"os"
	"path/filepath"
	"testing"

	"rel/research/domain"
)

func TestProposalFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "p.yaml")
	src := `id: p1
spec_version: "0.1"
model: m
sources:
  - {id: docs, kind: url, title: Docs, uri: "https://example.com"}
cards:
  - key: a
    items:
      - text: |
          ## Why?
          Because.
    citations: [{source: docs, locator: "§1"}]
  - key: b
    status: discarded
    items: [{text: x}]
    citations: [{source: docs, locator: "§2"}]
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := LoadProposalFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if p.Cards[0].Status != domain.ItemPending || p.Cards[1].Status != domain.ItemDiscarded {
		t.Fatalf("a missing status means pending; given ones stay: %v %v", p.Cards[0].Status, p.Cards[1].Status)
	}
	if p.Cards[0].Items[0].Text != "## Why?\nBecause.\n" {
		t.Fatalf("text = %q", p.Cards[0].Items[0].Text)
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}

	p.Cards[0].KnowledgeID = "c-1"
	out := filepath.Join(dir, "applied.yaml")
	if err := SaveProposalFile(out, p); err != nil {
		t.Fatal(err)
	}
	back, err := LoadProposalFile(out)
	if err != nil || back.Cards[0].KnowledgeID != "c-1" {
		t.Fatalf("round trip: %v %+v", err, back)
	}
}

func TestProposalFileRejectsUnknownFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.yaml")
	os.WriteFile(path, []byte("id: p1\nspec_version: \"0.1\"\nmodel: m\ncardz: []\n"), 0o644)
	if _, err := LoadProposalFile(path); err == nil {
		t.Fatal("a typo must not silently drop content")
	}
}
