package domain

import (
	"slices"
	"strings"
	"testing"
)

func rel(from, to NodeRef, t RelationType) *Relation {
	return &Relation{ID: from.String() + "-" + string(t) + "-" + to.String(), From: from, To: to, Type: t, Status: StatusPublished}
}

func requires(from, to string) *Relation {
	return rel(CardNode(from), CardNode(to), RelationRequires)
}

func deckRequires(from, to string) *Relation {
	return rel(DeckNode(from), DeckNode(to), RelationRequires)
}

func TestValidateDeckOrder(t *testing.T) {
	tests := []struct {
		name      string
		cards     []string
		relations []*Relation
		wantErr   bool
	}{
		{"prerequisite first", []string{"a", "b"}, []*Relation{requires("b", "a")}, false},
		{"prerequisite after dependent", []string{"b", "a"}, []*Relation{requires("b", "a")}, true},
		{"prerequisite outside deck is ignored", []string{"b", "c"}, []*Relation{requires("b", "a")}, false},
		{"types that don't order reading are ignored", []string{"b", "a"}, []*Relation{rel(CardNode("b"), CardNode("a"), RelationFollows)}, false},
		{"deck relations are ignored", []string{"b", "a"}, []*Relation{deckRequires("b", "a")}, false},
		{"chain in order", []string{"a", "b", "c"}, []*Relation{requires("b", "a"), requires("c", "b")}, false},
		{"chain out of order", []string{"a", "c", "b"}, []*Relation{requires("b", "a"), requires("c", "b")}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateDeckOrder(tt.cards, tt.relations); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestClosureGaps(t *testing.T) {
	tests := []struct {
		name      string
		cards     []string
		relations []*Relation
		covered   []string
		want      []ClosureGap
	}{
		{"all prerequisites in deck", []string{"a", "b"}, []*Relation{requires("b", "a")}, nil, nil},
		{"prerequisite covered by prerequisite deck", []string{"b"}, []*Relation{requires("b", "a")}, []string{"a"}, nil},
		{"missing prerequisite", []string{"b"}, []*Relation{requires("b", "a")}, nil, []ClosureGap{{CardID: "b", MissingCardID: "a"}}},
		{"relation from a card outside the deck is ignored", []string{"a"}, []*Relation{requires("z", "y")}, nil, nil},
		{"duplicate relations give one gap", []string{"b"}, []*Relation{requires("b", "a"), requires("b", "a")}, nil, []ClosureGap{{CardID: "b", MissingCardID: "a"}}},
		{
			"several gaps, sorted",
			[]string{"c", "b"},
			[]*Relation{requires("c", "x"), requires("b", "y"), requires("b", "a")},
			nil,
			[]ClosureGap{{CardID: "b", MissingCardID: "a"}, {CardID: "b", MissingCardID: "y"}, {CardID: "c", MissingCardID: "x"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ClosureGaps(tt.cards, tt.relations, tt.covered)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFindCycle(t *testing.T) {
	tests := []struct {
		name      string
		relations []*Relation
		wantCycle bool
	}{
		{"no relations", nil, false},
		{"chain", []*Relation{requires("c", "b"), requires("b", "a")}, false},
		{"diamond", []*Relation{requires("d", "b"), requires("d", "c"), requires("b", "a"), requires("c", "a")}, false},
		{"two-card cycle", []*Relation{requires("a", "b"), requires("b", "a")}, true},
		{"three-card cycle", []*Relation{requires("a", "b"), requires("b", "c"), requires("c", "a")}, true},
		{"deck cycle", []*Relation{deckRequires("d1", "d2"), deckRequires("d2", "d1")}, true},
		{"card and deck with the same id do not form a cycle", []*Relation{requires("x", "y"), deckRequires("y", "x")}, false},
		{"loop of a type that may cycle is fine", []*Relation{rel(CardNode("a"), CardNode("b"), RelationFollows), rel(CardNode("b"), CardNode("a"), RelationFollows)}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cycle := FindCycle(tt.relations)
			if (cycle != nil) != tt.wantCycle {
				t.Fatalf("cycle = %v, wantCycle %v", cycle, tt.wantCycle)
			}
			if cycle != nil && cycle[0] != cycle[len(cycle)-1] {
				t.Fatalf("cycle %v should start and end on the same node", cycle)
			}
		})
	}
}

func TestValidateTrackOrder(t *testing.T) {
	tests := []struct {
		name      string
		decks     []string
		relations []*Relation
		wantErr   bool
	}{
		{"no relations: the author's order stands", []string{"d1", "d2", "d3"}, nil, false},
		{"required deck comes first", []string{"d1", "d2"}, []*Relation{deckRequires("d2", "d1")}, false},
		{"required deck comes later", []string{"d2", "d1"}, []*Relation{deckRequires("d2", "d1")}, true},
		{"steps need no relation to the step before", []string{"d1", "d2", "d3"}, []*Relation{deckRequires("d3", "d1")}, false},
		{"relations outside the track are ignored", []string{"d1"}, []*Relation{deckRequires("d1", "d9")}, false},
		{"card relations do not order decks", []string{"d2", "d1"}, []*Relation{requires("d2", "d1")}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateTrackOrder(tt.decks, tt.relations); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestExpandTrack(t *testing.T) {
	published := map[string][]TrackStep{
		"replication": {DeckStep("r1"), DeckStep("r2")},
		"consensus":   {DeckStep("c1"), TrackStepOf("replication")},
		"loop":        {TrackStepOf("path")},
	}
	stepsOf := func(id string) ([]TrackStep, bool) { s, ok := published[id]; return s, ok }
	tests := []struct {
		name    string
		steps   []TrackStep
		want    string
		wantErr string
	}{
		{"decks only", []TrackStep{DeckStep("a"), DeckStep("b")}, "a b", ""},
		{"nested tracks flatten depth first", []TrackStep{DeckStep("intro"), TrackStepOf("consensus"), DeckStep("end")}, "intro c1 r1 r2 end", ""},
		{"a nested track with no published version", []TrackStep{TrackStepOf("draft-only")}, "", "has no published version"},
		{"contains itself through another track", []TrackStep{TrackStepOf("loop")}, "", "contains itself"},
		{"deck reached twice", []TrackStep{DeckStep("r1"), TrackStepOf("replication")}, "", "appears more than once"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ExpandTrack("path", tt.steps, stepsOf)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || strings.Join(got, " ") != tt.want {
				t.Fatalf("got %v, %v; want %s", got, err, tt.want)
			}
		})
	}
}
