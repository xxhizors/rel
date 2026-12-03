package main

import (
	"strings"
	"testing"

	"rel/research/domain"
)

func card(key string, items ...*domain.ProposedMedia) *domain.ProposedCard {
	return &domain.ProposedCard{Key: key, Items: items}
}

func text(s string) *domain.ProposedMedia { return &domain.ProposedMedia{Text: s} }

func diagram(src string) *domain.ProposedMedia {
	return &domain.ProposedMedia{Diagram: &domain.ProposedDiagram{Source: src}}
}

func findings(p *domain.Proposal, where string) []string {
	var out []string
	for _, f := range Lint(p) {
		if f.Where == where {
			out = append(out, f.What)
		}
	}
	return out
}

func TestLintFlagsVisualsThatFailTheTest(t *testing.T) {
	body := text(strings.Repeat("A sentence of ordinary length that fills a line or so. ", 8))
	p := &domain.Proposal{Cards: []*domain.ProposedCard{
		card("line", text("## Q?"), body, diagram("graph TD\n  A[One] --> B[Two]\n  B --> C[Three]\n")),
		card("fork", text("## Q?"), body, diagram("graph TD\n  A[One] --> B[Two]\n  A --> C[Three]\n")),
		card("three", text("## Q?"), body, diagram("xychart-beta\n  x-axis [a, b, c]\n  bar [1, 2, 3]\n")),
		card("short-timeline", text("## Q?"), body, diagram("timeline\n  2024 : one\n  2025 : two\n")),
	}}
	cases := map[string]string{"line": "straight flow", "three": "3 values", "short-timeline": "timeline of 2"}
	for key, want := range cases {
		got := strings.Join(findings(p, key), "; ")
		if !strings.Contains(got, want) {
			t.Errorf("%s: findings %q, want one about %q", key, got, want)
		}
	}
	if got := findings(p, "fork"); len(got) != 0 {
		t.Errorf("a flow that branches passes the test, got %q", got)
	}
}

func TestLintFlagsCardsOverAndUnderAScreen(t *testing.T) {
	long := text(strings.Repeat("A sentence of ordinary length that fills a line or so. ", 40))
	p := &domain.Proposal{Cards: []*domain.ProposedCard{
		card("long", text("## Q?"), long),
		card("thin", text("## Q?"), text("One line.")),
	}}
	if got := strings.Join(findings(p, "long"), ""); !strings.Contains(got, "split it") {
		t.Errorf("long card: %q", got)
	}
	if got := strings.Join(findings(p, "thin"), ""); !strings.Contains(got, "merge it") {
		t.Errorf("thin card: %q", got)
	}
}

func TestLintFlagsDecksMostlyVisual(t *testing.T) {
	chart := diagram("xychart-beta\n  x-axis [a, b, c, d]\n  bar [1, 2, 3, 4]\n")
	p := &domain.Proposal{
		Cards: []*domain.ProposedCard{card("a", text("## A?"), chart), card("b", text("## B?"), chart), card("c", text("## C?"))},
		Decks: []*domain.ProposedDeck{{Key: "d", Cards: []string{"a", "b", "c"}}},
	}
	if got := strings.Join(findings(p, "d"), ""); !strings.Contains(got, "2 of 3 cards") {
		t.Errorf("deck: %q", got)
	}
}

func TestLintChecksSpokenScriptsOnceADeckHasThem(t *testing.T) {
	script := strings.Repeat("A plain sentence for the ear. ", 12)
	spoken := func(key, s string) *domain.ProposedCard {
		c := card(key, text("## Q?"), text(strings.Repeat("Body text. ", 20)))
		c.Spoken = s
		return c
	}
	p := &domain.Proposal{
		Cards: []*domain.ProposedCard{
			spoken("good", script), spoken("missing", ""), spoken("short", "Too short."),
			spoken("marked", script+" **bold**"), spoken("other", ""),
		},
		Decks: []*domain.ProposedDeck{
			{Key: "listened", Cards: []string{"good", "missing", "short", "marked"}},
			{Key: "read-only", Cards: []string{"other"}},
		},
	}
	want := map[string]string{"missing": "no spoken script", "short": "spoken script of 2 words", "marked": "Markdown"}
	for key, w := range want {
		if got := strings.Join(findings(p, key), "; "); !strings.Contains(got, w) {
			t.Errorf("%s: %q, want %q", key, got, w)
		}
	}
	for _, key := range []string{"good", "other"} {
		for _, f := range findings(p, key) {
			if strings.Contains(f, "spoken") {
				t.Errorf("%s: unexpected %q", key, f)
			}
		}
	}
}
