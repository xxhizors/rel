package service

import (
	"fmt"

	"rel/knowledge/domain"
	"rel/pkg/lib"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_publishing_service.go --package=service --self_package=rel/knowledge/service BasePublishingService

// SubmitRequest names the card, deck or track to submit and the draft
// relations to review with it.
type SubmitRequest struct {
	Kind        domain.SubjectKind
	ID          string
	RelationIDs []string
}

// SubmitResult is everything now in review.
type SubmitResult struct {
	// Versions: the subject first, then the draft cards a deck included.
	Versions    []domain.VersionRef
	RelationIDs []string
	// ClosureGaps are warnings for a deck submission.
	ClosureGaps []ClosureGap
}

// DecisionOutcome is Review's verdict.
type DecisionOutcome string

const (
	OutcomeApprove DecisionOutcome = "approve"
	OutcomeReject  DecisionOutcome = "reject"
)

// ApplyDecisionRequest is a decided submission, as sent by Review.
type ApplyDecisionRequest struct {
	Outcome     DecisionOutcome
	Versions    []domain.VersionRef
	RelationIDs []string
	DecidedAt   int64
}

// BasePublishingService moves content between draft, in review and
// published.
type BasePublishingService interface {
	// Submit validates the subject's latest draft (and, for a deck, the draft
	// cards it pins), computes content hashes, moves everything to in review
	// and publishes VersionSubmitted. Retrying a submit that already
	// succeeded returns the same result and publishes the event again.
	Submit(ctx lib.CustomContext, req *SubmitRequest) (*SubmitResult, lib.CustomError)
	// ApplyDecision publishes (approve) or returns to draft (reject) every
	// version and relation in a decided submission. On approval it then
	// writes the published content to the graph and publishes the
	// …VersionPublished events. Retrying is safe: anything already in the
	// target state is left alone in MongoDB, and the graph is written again.
	ApplyDecision(ctx lib.CustomContext, req *ApplyDecisionRequest) lib.CustomError
}

type PublishingService struct {
	d *Deps
	v validator
}

func NewPublishingService(d *Deps) *PublishingService {
	return &PublishingService{d: d, v: validator{d: d}}
}

// ---------------------------------------------------------------------------
// Submit
// ---------------------------------------------------------------------------

func (s *PublishingService) Submit(ctx lib.CustomContext, req *SubmitRequest) (*SubmitResult, lib.CustomError) {
	actorID, cerr := actor(ctx)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if req == nil {
		return nil, invalid(ctx, "request is required")
	}
	rels, cerr := s.submittedRelations(ctx, actorID, req.RelationIDs)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	var plan *submitPlan
	switch req.Kind {
	case domain.SubjectCard:
		plan, cerr = s.planCard(ctx, actorID, req.ID, rels)
	case domain.SubjectDeck:
		plan, cerr = s.planDeck(ctx, actorID, req.ID, rels)
	case domain.SubjectTrack:
		plan, cerr = s.planTrack(ctx, actorID, req.ID, rels)
	default:
		return nil, invalid(ctx, fmt.Sprintf("unknown subject kind %q", req.Kind))
	}
	if cerr.IsNotEmpty() {
		return nil, cerr
	}

	if !plan.retry {
		cerr = s.d.Tx.WithTransaction(ctx, func(tx lib.CustomContext) lib.CustomError {
			return s.saveSubmitted(tx, plan, rels)
		})
		if cerr.IsNotEmpty() {
			return nil, cerr
		}
	}
	relIDs := make([]string, len(rels))
	for i, r := range rels {
		relIDs[i] = r.ID
	}
	event := &domain.VersionSubmitted{Versions: plan.refs(), RelationIDs: relIDs, AuthorID: actorID, SubmittedAt: s.d.Now().Unix()}
	if cerr := s.d.Events.Publish(ctx, event); cerr.IsNotEmpty() {
		return nil, cerr
	}
	return &SubmitResult{Versions: plan.refs(), RelationIDs: relIDs, ClosureGaps: plan.gaps}, lib.EmptyCustomError()
}

// submitPlan is what a submit will move to in review. Every version in it is
// the service's own copy, with its content hash already set.
type submitPlan struct {
	card  *domain.CardVersion   // card submission
	deck  *domain.DeckVersion   // deck submission
	track *domain.TrackVersion  // track submission
	cards []*domain.CardVersion // draft cards included with a deck
	gaps  []ClosureGap
	// retry is true when the subject is already in review: an earlier submit
	// succeeded and this call only repeats its event.
	retry bool
}

func (p *submitPlan) refs() []domain.VersionRef {
	var refs []domain.VersionRef
	switch {
	case p.card != nil:
		refs = append(refs, domain.VersionRef{Kind: domain.SubjectCard, ID: p.card.CardID, Version: p.card.Version})
	case p.deck != nil:
		refs = append(refs, domain.VersionRef{Kind: domain.SubjectDeck, ID: p.deck.DeckID, Version: p.deck.Version})
	case p.track != nil:
		refs = append(refs, domain.VersionRef{Kind: domain.SubjectTrack, ID: p.track.TrackID, Version: p.track.Version})
	}
	for _, c := range p.cards {
		refs = append(refs, domain.VersionRef{Kind: domain.SubjectCard, ID: c.CardID, Version: c.Version})
	}
	return refs
}

// submittedRelations loads the relations to submit: each must be the
// caller's, and a draft (or already in review, on a retry).
func (s *PublishingService) submittedRelations(ctx lib.CustomContext, actorID string, ids []string) ([]*domain.Relation, lib.CustomError) {
	if len(ids) == 0 {
		return nil, lib.EmptyCustomError()
	}
	found, cerr := s.d.Relations.ListByIDs(ctx, ids)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	byID := make(map[string]*domain.Relation, len(found))
	for _, r := range found {
		byID[r.ID] = r
	}
	out := make([]*domain.Relation, 0, len(ids))
	for _, id := range ids {
		r, ok := byID[id]
		switch {
		case !ok:
			return nil, invalid(ctx, "relation "+id+" does not exist")
		case r.CreatedBy != actorID:
			return nil, forbidden(ctx, "relation "+id+" belongs to another author")
		case r.Status == domain.StatusPublished:
			return nil, conflict(ctx, "relation "+id+" is already published")
		}
		out = append(out, r)
	}
	return out, lib.EmptyCustomError()
}

// draftOnly keeps the relations still in draft (on a retry some may already
// be in review).
func draftOnly(rels []*domain.Relation) []*domain.Relation {
	var out []*domain.Relation
	for _, r := range rels {
		if r.Status == domain.StatusDraft {
			out = append(out, r)
		}
	}
	return out
}

// latestForSubmit checks the caller authored the subject and decides from
// the latest version's status whether this is a new submit, a retry, or not
// allowed.
func latestForSubmit(ctx lib.CustomContext, what, authorID, actorID string, status domain.VersionStatus) (retry bool, cerr lib.CustomError) {
	if authorID != actorID {
		return false, forbidden(ctx, "only the author can submit "+what)
	}
	switch status {
	case domain.StatusDraft:
		return false, lib.EmptyCustomError()
	case domain.StatusInReview:
		return true, lib.EmptyCustomError()
	default:
		return false, conflict(ctx, what+" has no draft to submit")
	}
}

func (s *PublishingService) planCard(ctx lib.CustomContext, actorID, cardID string, rels []*domain.Relation) (*submitPlan, lib.CustomError) {
	card, cerr := s.d.Cards.GetCard(ctx, cardID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	latest, cerr := latestCardVersion(ctx, s.d, cardID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	retry, cerr := latestForSubmit(ctx, "card "+cardID, card.AuthorID, actorID, latest.Status)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if retry {
		return &submitPlan{card: latest, retry: true}, lib.EmptyCustomError()
	}
	res, cerr := s.v.card(ctx, latest, draftOnly(rels))
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if !res.OK() {
		return nil, notReady(ctx, "card "+cardID, res)
	}
	cv, cerr := s.withCardHash(ctx, latest)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	return &submitPlan{card: cv}, lib.EmptyCustomError()
}

func (s *PublishingService) planDeck(ctx lib.CustomContext, actorID, deckID string, rels []*domain.Relation) (*submitPlan, lib.CustomError) {
	deck, cerr := s.d.Decks.GetDeck(ctx, deckID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	latest, cerr := latestDeckVersion(ctx, s.d, deckID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	retry, cerr := latestForSubmit(ctx, "deck "+deckID, deck.AuthorID, actorID, latest.Status)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	pinned, cerr := s.d.Cards.GetCardVersions(ctx, latest.Cards)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if retry {
		// The cards submitted with the deck are its pinned cards by this
		// author that are in review.
		plan := &submitPlan{deck: latest, retry: true}
		for _, cv := range pinned {
			if cv.Status == domain.StatusInReview && cv.CreatedBy == actorID {
				plan.cards = append(plan.cards, cv)
			}
		}
		return plan, lib.EmptyCustomError()
	}

	check, cerr := s.v.deck(ctx, actorID, latest, draftOnly(rels))
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if !check.OK() {
		return nil, notReady(ctx, "deck "+deckID, &check.ValidationResult)
	}
	// Hash the included draft cards, then the deck over all its cards' hashes.
	cardHashes := make(map[domain.CardRef]string, len(latest.Cards))
	for _, cv := range pinned {
		if cv.Status == domain.StatusPublished {
			cardHashes[cv.Ref()] = cv.ContentHash
		}
	}
	drafts := make([]*domain.CardVersion, 0, len(check.DraftCards))
	for _, draft := range check.DraftCards {
		cv, cerr := s.withCardHash(ctx, draft)
		if cerr.IsNotEmpty() {
			return nil, cerr
		}
		cardHashes[cv.Ref()] = cv.ContentHash
		drafts = append(drafts, cv)
	}
	coverSHA, cerr := s.assetSHAs(ctx, latest.Assets())
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	hash, err := domain.DeckContentHash(latest, cardHashes, coverSHA)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, err)
	}
	dv := *latest
	dv.ContentHash = hash
	return &submitPlan{deck: &dv, cards: drafts, gaps: check.ClosureGaps}, lib.EmptyCustomError()
}

func (s *PublishingService) planTrack(ctx lib.CustomContext, actorID, trackID string, rels []*domain.Relation) (*submitPlan, lib.CustomError) {
	track, cerr := s.d.Tracks.GetTrack(ctx, trackID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	latest, cerr := latestTrackVersion(ctx, s.d, trackID)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	retry, cerr := latestForSubmit(ctx, "track "+trackID, track.AuthorID, actorID, latest.Status)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if retry {
		return &submitPlan{track: latest, retry: true}, lib.EmptyCustomError()
	}
	res, cerr := s.v.track(ctx, latest, draftOnly(rels))
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if !res.OK() {
		return nil, notReady(ctx, "track "+trackID, res)
	}
	hash, err := domain.TrackContentHash(latest)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, err)
	}
	tv := *latest
	tv.ContentHash = hash
	return &submitPlan{track: &tv}, lib.EmptyCustomError()
}

// withCardHash returns a copy of cv with its content hash set, computed from
// its content and its assets' SHA-256. cv itself is not modified.
func (s *PublishingService) withCardHash(ctx lib.CustomContext, cv *domain.CardVersion) (*domain.CardVersion, lib.CustomError) {
	var ids []string
	for _, m := range cv.MediaItems {
		if m == nil {
			continue
		}
		for _, u := range m.Assets() {
			ids = append(ids, u.AssetID)
		}
	}
	var uses []domain.AssetUse
	for _, id := range ids {
		uses = append(uses, domain.AssetUse{AssetID: id})
	}
	shas, cerr := s.assetSHAs(ctx, uses)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	hash, err := domain.CardContentHash(cv, shas)
	if err != nil {
		return nil, lib.NewCustomError(ctx, lib.ErrorCodeInternalServerError, err)
	}
	c := *cv
	c.ContentHash = hash
	return &c, lib.EmptyCustomError()
}

// assetSHAs returns the SHA-256 of each used asset, by asset id.
func (s *PublishingService) assetSHAs(ctx lib.CustomContext, uses []domain.AssetUse) (map[string]string, lib.CustomError) {
	if len(uses) == 0 {
		return map[string]string{}, lib.EmptyCustomError()
	}
	ids := make([]string, len(uses))
	for i, u := range uses {
		ids[i] = u.AssetID
	}
	assets, cerr := s.d.Assets.GetMany(ctx, ids)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	shas := make(map[string]string, len(assets))
	for id, a := range assets {
		shas[id] = a.SHA256
	}
	return shas, lib.EmptyCustomError()
}

// saveSubmitted saves an in-review copy of everything in the plan, and of the
// draft relations.
func (s *PublishingService) saveSubmitted(tx lib.CustomContext, plan *submitPlan, rels []*domain.Relation) lib.CustomError {
	toReview := func(status domain.VersionStatus) (domain.VersionStatus, lib.CustomError) {
		next, err := domain.NextStatus(status, domain.ActionSubmit)
		if err != nil {
			return status, conflict(tx, err.Error())
		}
		return next, lib.EmptyCustomError()
	}
	cards := plan.cards
	if plan.card != nil {
		cards = append([]*domain.CardVersion{plan.card}, cards...)
	}
	for _, cv := range cards {
		status, cerr := toReview(cv.Status)
		if cerr.IsNotEmpty() {
			return cerr
		}
		c := *cv
		c.Status = status
		if cerr := s.d.Cards.SaveCardVersion(tx, &c); cerr.IsNotEmpty() {
			return cerr
		}
	}
	if plan.deck != nil {
		status, cerr := toReview(plan.deck.Status)
		if cerr.IsNotEmpty() {
			return cerr
		}
		dv := *plan.deck
		dv.Status = status
		if cerr := s.d.Decks.SaveDeckVersion(tx, &dv); cerr.IsNotEmpty() {
			return cerr
		}
	}
	if plan.track != nil {
		status, cerr := toReview(plan.track.Status)
		if cerr.IsNotEmpty() {
			return cerr
		}
		tv := *plan.track
		tv.Status = status
		if cerr := s.d.Tracks.SaveTrackVersion(tx, &tv); cerr.IsNotEmpty() {
			return cerr
		}
	}
	for _, rel := range draftOnly(rels) {
		status, cerr := toReview(rel.Status)
		if cerr.IsNotEmpty() {
			return cerr
		}
		r := *rel
		r.Status = status
		if cerr := s.d.Relations.Save(tx, &r); cerr.IsNotEmpty() {
			return cerr
		}
	}
	return lib.EmptyCustomError()
}

// ---------------------------------------------------------------------------
// ApplyDecision
// ---------------------------------------------------------------------------

func (s *PublishingService) ApplyDecision(ctx lib.CustomContext, req *ApplyDecisionRequest) lib.CustomError {
	if req == nil {
		return invalid(ctx, "request is required")
	}
	var action domain.VersionAction
	var target domain.VersionStatus
	switch req.Outcome {
	case OutcomeApprove:
		action, target = domain.ActionApprove, domain.StatusPublished
	case OutcomeReject:
		action, target = domain.ActionReject, domain.StatusDraft
	default:
		return invalid(ctx, fmt.Sprintf("unknown outcome %q", req.Outcome))
	}
	if len(req.Versions) == 0 {
		return invalid(ctx, "a decision needs at least one version")
	}

	loaded, cerr := s.loadDecided(ctx, req)
	if cerr.IsNotEmpty() {
		return cerr
	}
	// move returns the new status, or false if already in the target state
	// (a retry). Anything else is a mismatch with the submission.
	move := func(what string, status domain.VersionStatus) (domain.VersionStatus, bool, lib.CustomError) {
		if status == target {
			return status, false, lib.EmptyCustomError()
		}
		next, err := domain.NextStatus(status, action)
		if err != nil {
			return status, false, conflict(ctx, what+": "+err.Error())
		}
		return next, true, lib.EmptyCustomError()
	}
	publishedAt := func(status domain.VersionStatus) int64 {
		if status == domain.StatusPublished {
			return req.DecidedAt
		}
		return 0
	}

	// loaded holds the service's own copies, so updating them in place is
	// safe; they become the published (or draft) versions written below.
	cerr = s.d.Tx.WithTransaction(ctx, func(tx lib.CustomContext) lib.CustomError {
		for _, cv := range loaded.cards {
			next, changed, cerr := move(fmt.Sprintf("card %s v%d", cv.CardID, cv.Version), cv.Status)
			if cerr.IsNotEmpty() {
				return cerr
			}
			if changed {
				cv.Status, cv.PublishedAt = next, publishedAt(next)
				if cerr := s.d.Cards.SaveCardVersion(tx, cv); cerr.IsNotEmpty() {
					return cerr
				}
			}
		}
		for _, dv := range loaded.decks {
			next, changed, cerr := move(fmt.Sprintf("deck %s v%d", dv.DeckID, dv.Version), dv.Status)
			if cerr.IsNotEmpty() {
				return cerr
			}
			if changed {
				dv.Status, dv.PublishedAt = next, publishedAt(next)
				if cerr := s.d.Decks.SaveDeckVersion(tx, dv); cerr.IsNotEmpty() {
					return cerr
				}
			}
		}
		for _, tv := range loaded.tracks {
			next, changed, cerr := move(fmt.Sprintf("track %s v%d", tv.TrackID, tv.Version), tv.Status)
			if cerr.IsNotEmpty() {
				return cerr
			}
			if changed {
				tv.Status, tv.PublishedAt = next, publishedAt(next)
				if cerr := s.d.Tracks.SaveTrackVersion(tx, tv); cerr.IsNotEmpty() {
					return cerr
				}
			}
		}
		for _, r := range loaded.relations {
			next, changed, cerr := move("relation "+r.ID, r.Status)
			if cerr.IsNotEmpty() {
				return cerr
			}
			if changed {
				r.Status = next
				if cerr := s.d.Relations.Save(tx, r); cerr.IsNotEmpty() {
					return cerr
				}
			}
		}
		return lib.EmptyCustomError()
	})
	if cerr.IsNotEmpty() || req.Outcome == OutcomeReject {
		return cerr
	}

	// Approved: write the published content to the graph (every time, so a
	// retry repairs a failed earlier attempt), then announce it.
	if cerr := s.syncGraph(ctx, loaded); cerr.IsNotEmpty() {
		return cerr
	}
	return s.publishEvents(ctx, loaded)
}

// decided holds the service's own copies of every version and relation of a
// decided submission.
type decided struct {
	cards     []*domain.CardVersion
	decks     []*domain.DeckVersion
	tracks    []*domain.TrackVersion
	relations []*domain.Relation
}

func (s *PublishingService) loadDecided(ctx lib.CustomContext, req *ApplyDecisionRequest) (*decided, lib.CustomError) {
	out := &decided{}
	for _, ref := range req.Versions {
		switch ref.Kind {
		case domain.SubjectCard:
			cv, cerr := s.d.Cards.GetCardVersion(ctx, ref.ID, ref.Version)
			if cerr.IsNotEmpty() {
				return nil, cerr
			}
			c := *cv
			out.cards = append(out.cards, &c)
		case domain.SubjectDeck:
			dv, cerr := s.d.Decks.GetDeckVersion(ctx, ref.ID, ref.Version)
			if cerr.IsNotEmpty() {
				return nil, cerr
			}
			d := *dv
			out.decks = append(out.decks, &d)
		case domain.SubjectTrack:
			tv, cerr := s.d.Tracks.GetTrackVersion(ctx, ref.ID, ref.Version)
			if cerr.IsNotEmpty() {
				return nil, cerr
			}
			t := *tv
			out.tracks = append(out.tracks, &t)
		default:
			return nil, invalid(ctx, fmt.Sprintf("unknown version kind %q", ref.Kind))
		}
	}
	if len(req.RelationIDs) > 0 {
		rels, cerr := s.d.Relations.ListByIDs(ctx, req.RelationIDs)
		if cerr.IsNotEmpty() {
			return nil, cerr
		}
		if len(rels) != len(req.RelationIDs) {
			return nil, invalid(ctx, "some relations in the decision do not exist")
		}
		for _, rel := range rels {
			r := *rel
			out.relations = append(out.relations, &r)
		}
	}
	return out, lib.EmptyCustomError()
}

// syncGraph writes approved content to Neo4j: tags, then cards, decks and
// tracks with their identities, then relations. Every write is idempotent.
func (s *PublishingService) syncGraph(ctx lib.CustomContext, d *decided) lib.CustomError {
	if cerr := s.syncTags(ctx, d); cerr.IsNotEmpty() {
		return cerr
	}
	for _, cv := range d.cards {
		card, cerr := s.d.Cards.GetCard(ctx, cv.CardID)
		if cerr.IsNotEmpty() {
			return cerr
		}
		if cerr := s.d.Graph.UpsertCard(ctx, card); cerr.IsNotEmpty() {
			return cerr
		}
		if cerr := s.d.Graph.UpsertCardVersion(ctx, cv); cerr.IsNotEmpty() {
			return cerr
		}
	}
	for _, dv := range d.decks {
		deck, cerr := s.d.Decks.GetDeck(ctx, dv.DeckID)
		if cerr.IsNotEmpty() {
			return cerr
		}
		if cerr := s.d.Graph.UpsertDeck(ctx, deck); cerr.IsNotEmpty() {
			return cerr
		}
		if cerr := s.d.Graph.UpsertDeckVersion(ctx, dv); cerr.IsNotEmpty() {
			return cerr
		}
	}
	for _, tv := range d.tracks {
		track, cerr := s.d.Tracks.GetTrack(ctx, tv.TrackID)
		if cerr.IsNotEmpty() {
			return cerr
		}
		if cerr := s.d.Graph.UpsertTrack(ctx, track); cerr.IsNotEmpty() {
			return cerr
		}
		if cerr := s.d.Graph.UpsertTrackVersion(ctx, tv); cerr.IsNotEmpty() {
			return cerr
		}
	}
	for _, r := range d.relations {
		if cerr := s.d.Graph.UpsertRelation(ctx, r); cerr.IsNotEmpty() {
			return cerr
		}
	}
	return lib.EmptyCustomError()
}

// syncTags upserts every tag the approved versions use, with its name.
func (s *PublishingService) syncTags(ctx lib.CustomContext, d *decided) lib.CustomError {
	used := map[string]bool{}
	for _, cv := range d.cards {
		for _, t := range cv.Tags {
			used[t] = true
		}
	}
	for _, dv := range d.decks {
		for _, t := range dv.Tags {
			used[t] = true
		}
	}
	if len(used) == 0 {
		return lib.EmptyCustomError()
	}
	tags, cerr := s.d.Tags.List(ctx)
	if cerr.IsNotEmpty() {
		return cerr
	}
	for _, t := range tags {
		if used[t.Slug] {
			if cerr := s.d.Graph.UpsertTag(ctx, t); cerr.IsNotEmpty() {
				return cerr
			}
		}
	}
	return lib.EmptyCustomError()
}

func (s *PublishingService) publishEvents(ctx lib.CustomContext, d *decided) lib.CustomError {
	var events []interface{}
	for _, cv := range d.cards {
		events = append(events, &domain.CardVersionPublished{Card: cv.Ref(), PublishedAt: cv.PublishedAt})
	}
	for _, dv := range d.decks {
		events = append(events, &domain.DeckVersionPublished{DeckID: dv.DeckID, Version: dv.Version, PublishedAt: dv.PublishedAt})
	}
	for _, tv := range d.tracks {
		events = append(events, &domain.TrackVersionPublished{TrackID: tv.TrackID, Version: tv.Version, PublishedAt: tv.PublishedAt})
	}
	for _, e := range events {
		if cerr := s.d.Events.Publish(ctx, e); cerr.IsNotEmpty() {
			return cerr
		}
	}
	return lib.EmptyCustomError()
}
