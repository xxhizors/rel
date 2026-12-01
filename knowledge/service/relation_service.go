package service

import (
	"rel/knowledge/domain"
	"rel/pkg/lib"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_relation_service.go --package=service --self_package=rel/knowledge/service BaseRelationService

// AddRelationRequest describes a relation to add: From <Type> To.
type AddRelationRequest struct {
	From domain.NodeRef
	To   domain.NodeRef
	Type domain.RelationType
	Data map[string]string
}

// BaseRelationService manages draft relations between cards or decks.
type BaseRelationService interface {
	// AddRelation adds a draft relation owned by the caller. It is
	// idempotent: if the caller already has a draft relation with the same
	// from, to and type, that relation is returned instead (data unchanged).
	AddRelation(ctx lib.CustomContext, req *AddRelationRequest) (*domain.Relation, lib.CustomError)
	// RemoveRelation removes one of the caller's draft relations.
	RemoveRelation(ctx lib.CustomContext, relationID string) lib.CustomError
}

type RelationService struct {
	d *Deps
}

func NewRelationService(d *Deps) *RelationService {
	return &RelationService{d: d}
}

func (s *RelationService) AddRelation(ctx lib.CustomContext, req *AddRelationRequest) (*domain.Relation, lib.CustomError) {
	actorID, cerr := actor(ctx)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if req == nil {
		return nil, invalid(ctx, "request is required")
	}
	rel := &domain.Relation{
		ID:        s.d.NewID(),
		From:      req.From,
		To:        req.To,
		Type:      req.Type,
		Data:      req.Data,
		Status:    domain.StatusDraft,
		CreatedBy: actorID,
		CreatedAt: s.d.Now().Unix(),
	}
	if err := rel.Validate(); err != nil {
		return nil, invalid(ctx, err.Error())
	}
	for _, n := range []domain.NodeRef{req.From, req.To} {
		if cerr := s.nodeExists(ctx, n); cerr.IsNotEmpty() {
			return nil, cerr
		}
	}
	// Idempotency: a retry finds the relation the first call created.
	existing, cerr := s.d.Relations.ListFrom(ctx, []domain.NodeRef{req.From})
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	for _, r := range existing {
		if r.To == req.To && r.Type == req.Type && r.Status == domain.StatusDraft && r.CreatedBy == actorID {
			return r, lib.EmptyCustomError()
		}
	}
	if cerr := s.d.Relations.Save(ctx, rel); cerr.IsNotEmpty() {
		return nil, cerr
	}
	return rel, lib.EmptyCustomError()
}

func (s *RelationService) RemoveRelation(ctx lib.CustomContext, relationID string) lib.CustomError {
	actorID, cerr := actor(ctx)
	if cerr.IsNotEmpty() {
		return cerr
	}
	rel, cerr := s.d.Relations.Get(ctx, relationID)
	if cerr.IsNotEmpty() {
		return cerr
	}
	if rel.CreatedBy != actorID {
		return forbidden(ctx, "only the author can remove relation "+relationID)
	}
	if rel.Status != domain.StatusDraft {
		return conflict(ctx, "relation "+relationID+" is "+string(rel.Status)+"; only draft relations can be removed")
	}
	return s.d.Relations.Delete(ctx, relationID)
}

func (s *RelationService) nodeExists(ctx lib.CustomContext, n domain.NodeRef) lib.CustomError {
	switch n.Kind {
	case domain.NodeCard:
		_, cerr := s.d.Cards.GetCard(ctx, n.ID)
		return cerr
	case domain.NodeDeck:
		_, cerr := s.d.Decks.GetDeck(ctx, n.ID)
		return cerr
	default:
		return invalid(ctx, "unknown node kind "+string(n.Kind))
	}
}
