package domain

import (
	"cmp"
	"fmt"
	"slices"
)

// The functions in this file are pure checks over the knowledge graph. Callers
// pass in the relations that matter (usually the published ones plus those in
// the submission being checked). Which relations affect reading order or must
// stay acyclic comes from each type's RelationTypeDef, not from hard-coded
// types.

// readingOrderEdges returns (from, to) id pairs for every relation between two
// nodes of the given kind whose type orders reading: To must be read before
// From.
func readingOrderEdges(relations []*Relation, kind NodeKind) [][2]string {
	var edges [][2]string
	for _, r := range relations {
		if r == nil {
			continue
		}
		def, ok := r.Type.Def()
		if !ok || !def.OrdersReading || r.From.Kind != kind || r.To.Kind != kind {
			continue
		}
		edges = append(edges, [2]string{r.From.ID, r.To.ID})
	}
	return edges
}

// ValidateDeckOrder enforces the hard rule: within a deck, a card never comes
// before a card it depends on. Relations involving cards outside the deck are
// ignored here; see ClosureGaps.
func ValidateDeckOrder(cardIDs []string, relations []*Relation) error {
	position := make(map[string]int, len(cardIDs))
	for i, id := range cardIDs {
		position[id] = i
	}
	for _, e := range readingOrderEdges(relations, NodeCard) {
		dependent, ok1 := position[e[0]]
		prerequisite, ok2 := position[e[1]]
		if ok1 && ok2 && dependent < prerequisite {
			return fmt.Errorf("card %s depends on card %s, so it cannot come before it", e[0], e[1])
		}
	}
	return nil
}

// ClosureGap is one prerequisite a deck neither teaches nor gets from a
// prerequisite deck.
type ClosureGap struct {
	CardID        string `json:"cardId"`
	MissingCardID string `json:"missingCardId"`
}

// ClosureGaps returns the soft-rule warnings for a deck: every card that
// depends on a card which is neither in the deck nor in coveredCardIDs (the
// cards of the decks this deck requires). Gaps are sorted and de-duplicated.
func ClosureGaps(cardIDs []string, relations []*Relation, coveredCardIDs []string) []ClosureGap {
	inDeck := make(map[string]bool, len(cardIDs))
	for _, id := range cardIDs {
		inDeck[id] = true
	}
	covered := make(map[string]bool, len(coveredCardIDs))
	for _, id := range coveredCardIDs {
		covered[id] = true
	}
	var gaps []ClosureGap
	for _, e := range readingOrderEdges(relations, NodeCard) {
		if inDeck[e[0]] && !inDeck[e[1]] && !covered[e[1]] {
			gaps = append(gaps, ClosureGap{CardID: e[0], MissingCardID: e[1]})
		}
	}
	slices.SortFunc(gaps, func(a, b ClosureGap) int {
		return cmp.Or(cmp.Compare(a.CardID, b.CardID), cmp.Compare(a.MissingCardID, b.MissingCardID))
	})
	return slices.Compact(gaps)
}

// FindCycle returns the nodes of one cycle among relations of any acyclic type
// (first node repeated at the end), or nil if there is none. Each acyclic type
// is checked on its own.
func FindCycle(relations []*Relation) []NodeRef {
	byType := make(map[RelationType][]*Relation)
	for _, r := range relations {
		if r == nil {
			continue
		}
		if def, ok := r.Type.Def(); ok && def.Acyclic {
			byType[r.Type] = append(byType[r.Type], r)
		}
	}
	types := make([]RelationType, 0, len(byType))
	for t := range byType {
		types = append(types, t)
	}
	slices.Sort(types)
	for _, t := range types {
		if c := findCycle(byType[t]); c != nil {
			return c
		}
	}
	return nil
}

func findCycle(relations []*Relation) []NodeRef {
	edges := make(map[NodeRef][]NodeRef)
	var nodes []NodeRef
	for _, r := range relations {
		if _, ok := edges[r.From]; !ok {
			nodes = append(nodes, r.From)
		}
		edges[r.From] = append(edges[r.From], r.To)
	}
	slices.SortFunc(nodes, func(a, b NodeRef) int { return cmp.Compare(a.String(), b.String()) })

	const (
		unvisited = 0
		visiting  = 1
		done      = 2
	)
	state := make(map[NodeRef]int)
	var path []NodeRef

	var visit func(n NodeRef) []NodeRef
	visit = func(n NodeRef) []NodeRef {
		state[n] = visiting
		path = append(path, n)
		for _, next := range edges[n] {
			switch state[next] {
			case visiting:
				cycle := slices.Clone(path[slices.Index(path, next):])
				return append(cycle, next)
			case unvisited:
				if c := visit(next); c != nil {
					return c
				}
			}
		}
		path = path[:len(path)-1]
		state[n] = done
		return nil
	}

	for _, n := range nodes {
		if state[n] == unvisited {
			if c := visit(n); c != nil {
				return c
			}
		}
	}
	return nil
}

// ValidateTrackSteps checks that each step in a track follows a relation: for
// consecutive decks A then B, there must be a deck-to-deck relation whose type
// orders reading, from B to A (e.g. "B requires A").
func ValidateTrackSteps(deckIDs []string, relations []*Relation) error {
	ordered := make(map[[2]string]bool)
	for _, e := range readingOrderEdges(relations, NodeDeck) {
		ordered[e] = true
	}
	for i := 1; i < len(deckIDs); i++ {
		prev, next := deckIDs[i-1], deckIDs[i]
		if !ordered[[2]string{next, prev}] {
			return fmt.Errorf("track step %s -> %s has no relation (%s requires %s)", prev, next, next, prev)
		}
	}
	return nil
}
