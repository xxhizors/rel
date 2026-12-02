package domain

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// NodeKind is the kind of thing a relation connects.
type NodeKind string

const (
	NodeCard NodeKind = "card"
	NodeDeck NodeKind = "deck"
)

func (k NodeKind) IsValid() bool {
	return k == NodeCard || k == NodeDeck
}

// NodeRef identifies one node in the knowledge graph.
type NodeRef struct {
	Kind NodeKind `json:"kind" bson:"kind"`
	ID   string   `json:"id" bson:"id"`
}

func CardNode(id string) NodeRef { return NodeRef{Kind: NodeCard, ID: id} }
func DeckNode(id string) NodeRef { return NodeRef{Kind: NodeDeck, ID: id} }

func (n NodeRef) String() string { return string(n.Kind) + ":" + n.ID }

func (n NodeRef) Validate() error {
	if !n.Kind.IsValid() {
		return fmt.Errorf("node: unknown kind %q", n.Kind)
	}
	if n.ID == "" {
		return fmt.Errorf("node: %s id is required", n.Kind)
	}
	return nil
}

// RelationType is the meaning of a relation. Every relation reads as a
// sentence, From <type> To, e.g. "B requires A". The set of types is closed:
// adding one means adding an entry to relationTypes.
type RelationType string

const (
	RelationRequires    RelationType = "requires"    // B requires A: A must be understood before B
	RelationFollows     RelationType = "follows"     // B follows A: B is the next development after A in a story
	RelationUpdates     RelationType = "updates"     // B updates A: B revises A
	RelationContradicts RelationType = "contradicts" // B contradicts A: B corrects A
	RelationSeeAlso     RelationType = "see_also"    // card see_also deck: the deck is further reading for the card
)

// EndpointPair is one allowed combination of node kinds for a relation type.
type EndpointPair struct {
	From NodeKind
	To   NodeKind
}

// DataKey is one property a relation of a given type may carry.
type DataKey struct {
	Name     string
	Required bool
}

// RelationTypeDef holds the rules for one relation type.
type RelationTypeDef struct {
	// Endpoints lists the node kinds this type may connect.
	Endpoints []EndpointPair
	// OrdersReading means To must be read before From (within a deck, and
	// between consecutive decks in a track).
	OrdersReading bool
	// Acyclic means relations of this type must never form a cycle.
	Acyclic bool
	// DataKeys lists the only keys allowed in Relation.Data.
	DataKeys []DataKey
}

var (
	cardToCard = EndpointPair{From: NodeCard, To: NodeCard}
	deckToDeck = EndpointPair{From: NodeDeck, To: NodeDeck}
	cardToDeck = EndpointPair{From: NodeCard, To: NodeDeck}
)

// relationTypes is the single place relation types are defined.
var relationTypes = map[RelationType]*RelationTypeDef{
	RelationRequires: {
		Endpoints:     []EndpointPair{cardToCard, deckToDeck},
		OrdersReading: true,
		Acyclic:       true,
	},
	RelationFollows: {
		Endpoints: []EndpointPair{cardToCard},
	},
	RelationUpdates: {
		Endpoints: []EndpointPair{cardToCard},
		DataKeys:  []DataKey{{Name: "reason", Required: true}},
	},
	RelationContradicts: {
		Endpoints: []EndpointPair{cardToCard},
		DataKeys:  []DataKey{{Name: "reason", Required: true}, {Name: "source"}},
	},
	// Further reading: shown at the end of the card as a link to the deck.
	// It does not order reading, and two cards may point at each other's
	// decks.
	RelationSeeAlso: {
		Endpoints: []EndpointPair{cardToDeck},
	},
}

// Def returns the rules for this relation type, and false if the type is not
// defined. The returned rules are shared and must not be modified.
func (t RelationType) Def() (*RelationTypeDef, bool) {
	def, ok := relationTypes[t]
	return def, ok
}

func (t RelationType) IsValid() bool {
	_, ok := relationTypes[t]
	return ok
}

// Relation is a directed, typed link between two nodes (cards or decks), with
// optional data whose keys are fixed by its type. It is reviewed as part of the
// submission that adds it, so it carries a status.
type Relation struct {
	ID        string            `json:"id" bson:"id"`
	From      NodeRef           `json:"from" bson:"from"`
	To        NodeRef           `json:"to" bson:"to"`
	Type      RelationType      `json:"type" bson:"type"`
	Data      map[string]string `json:"data,omitempty" bson:"data,omitempty"`
	Status    VersionStatus     `json:"status" bson:"status"`
	CreatedBy string            `json:"createdBy" bson:"createdBy"`
	CreatedAt int64             `json:"createdAt" bson:"createdAt"`
}

func (r *Relation) Validate() error {
	if r.ID == "" {
		return errors.New("relation: id is required")
	}
	if err := r.From.Validate(); err != nil {
		return fmt.Errorf("relation %s: from: %w", r.ID, err)
	}
	if err := r.To.Validate(); err != nil {
		return fmt.Errorf("relation %s: to: %w", r.ID, err)
	}
	if r.From == r.To {
		return fmt.Errorf("relation %s: %s cannot relate to itself", r.ID, r.From)
	}
	def, ok := r.Type.Def()
	if !ok {
		return fmt.Errorf("relation %s: unknown type %q", r.ID, r.Type)
	}
	if !slices.Contains(def.Endpoints, EndpointPair{From: r.From.Kind, To: r.To.Kind}) {
		return fmt.Errorf("relation %s: %s cannot connect %s to %s", r.ID, r.Type, r.From.Kind, r.To.Kind)
	}
	if err := validateRelationData(r.Data, def.DataKeys); err != nil {
		return fmt.Errorf("relation %s (%s): %w", r.ID, r.Type, err)
	}
	if !r.Status.IsValid() {
		return fmt.Errorf("relation %s: unknown status %q", r.ID, r.Status)
	}
	return nil
}

func validateRelationData(data map[string]string, keys []DataKey) error {
	allowed := make(map[string]bool, len(keys))
	for _, k := range keys {
		allowed[k.Name] = true
		if k.Required && strings.TrimSpace(data[k.Name]) == "" {
			return fmt.Errorf("data %q is required", k.Name)
		}
	}
	for k := range data {
		if !allowed[k] {
			return fmt.Errorf("data %q is not allowed", k)
		}
	}
	return nil
}
