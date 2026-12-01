package service

import (
	"fmt"
	"slices"
	"strings"

	"rel/knowledge/domain"
	"rel/knowledge/repository"
	"rel/pkg/lib"
)

// validator holds the automated readiness checks shared by Validate… and
// Submit, so the two can never disagree.
//
// Each check considers the published relations plus "pending" relations: the
// draft relations that would be reviewed together with the subject. Validate…
// passes the caller's own draft relations as a preview; Submit passes exactly
// the relations being submitted.
type validator struct {
	d *Deps
}

// pendingDrafts returns the caller's draft relations starting at any of nodes.
func (v validator) pendingDrafts(ctx lib.CustomContext, actorID string, nodes []domain.NodeRef) ([]*domain.Relation, lib.CustomError) {
	rels, cerr := v.d.Relations.ListFrom(ctx, nodes)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	var out []*domain.Relation
	for _, r := range rels {
		if r.Status == domain.StatusDraft && r.CreatedBy == actorID {
			out = append(out, r)
		}
	}
	return out, lib.EmptyCustomError()
}

// relationsFrom returns published relations starting at nodes, plus pending.
func (v validator) relationsFrom(ctx lib.CustomContext, nodes []domain.NodeRef, pending []*domain.Relation) ([]*domain.Relation, lib.CustomError) {
	rels, cerr := v.d.Relations.ListFrom(ctx, nodes)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	seen := map[string]bool{}
	var out []*domain.Relation
	for _, r := range rels {
		if r.Status == domain.StatusPublished {
			out = append(out, r)
			seen[r.ID] = true
		}
	}
	for _, r := range pending {
		if !seen[r.ID] {
			out = append(out, r)
			seen[r.ID] = true
		}
	}
	return out, lib.EmptyCustomError()
}

// tagErrors checks slugs against the tag list.
func (v validator) tagErrors(ctx lib.CustomContext, slugs []string) ([]string, lib.CustomError) {
	if len(slugs) == 0 {
		return nil, lib.EmptyCustomError()
	}
	tags, cerr := v.d.Tags.List(ctx)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	list := make(map[string]*domain.Tag, len(tags))
	for _, t := range tags {
		list[t.Slug] = t
	}
	if err := domain.ValidateTags(slugs, list); err != nil {
		return []string{err.Error()}, lib.EmptyCustomError()
	}
	return nil, lib.EmptyCustomError()
}

// cycleErrors reports a cycle among acyclic relation types once pending
// relations are added to the published graph. For each pending relation
// "X <type> Y" it loads what is published-reachable from Y; a cycle through
// published and pending relations alike is then found in memory.
func (v validator) cycleErrors(ctx lib.CustomContext, pending []*domain.Relation) ([]string, lib.CustomError) {
	var candidates []*domain.Relation
	for _, r := range pending {
		if def, ok := r.Type.Def(); ok && def.Acyclic {
			candidates = append(candidates, r)
		}
	}
	if len(candidates) == 0 {
		return nil, lib.EmptyCustomError()
	}
	all := slices.Clone(candidates)
	for _, r := range candidates {
		reach, cerr := v.d.Graph.ReachableFrom(ctx, r.To, r.Type)
		if cerr.IsNotEmpty() {
			return nil, cerr
		}
		all = append(all, reach...)
	}
	if cycle := domain.FindCycle(all); cycle != nil {
		names := make([]string, len(cycle))
		for i, n := range cycle {
			names[i] = n.String()
		}
		return []string{"relations would form a cycle: " + strings.Join(names, " -> ")}, lib.EmptyCustomError()
	}
	return nil, lib.EmptyCustomError()
}

// card checks a card version is ready for review: complete content, known
// tags, uploaded media files, and no cycle from its pending relations.
func (v validator) card(ctx lib.CustomContext, cv *domain.CardVersion, pending []*domain.Relation) (*ValidationResult, lib.CustomError) {
	res := &ValidationResult{}
	if err := cv.Validate(); err != nil {
		res.Errors = append(res.Errors, err.Error())
	}
	tagErrs, cerr := v.tagErrors(ctx, cv.Tags)
	if cerr.IsNotEmpty() {
		return res, cerr
	}
	res.Errors = append(res.Errors, tagErrs...)

	var uses []domain.AssetUse
	for _, m := range cv.MediaItems {
		if m != nil {
			uses = append(uses, m.Assets()...)
		}
	}
	assetErrs, cerr := v.assetErrors(ctx, uses)
	if cerr.IsNotEmpty() {
		return res, cerr
	}
	res.Errors = append(res.Errors, assetErrs...)

	cycleErrs, cerr := v.cycleErrors(ctx, pending)
	if cerr.IsNotEmpty() {
		return res, cerr
	}
	res.Errors = append(res.Errors, cycleErrs...)
	return res, lib.EmptyCustomError()
}

// assetErrors checks stored files referenced by a card's media items or a
// deck's cover: the asset exists, has the type it is used as, and its file has
// been uploaded with the expected size.
func (v validator) assetErrors(ctx lib.CustomContext, uses []domain.AssetUse) ([]string, lib.CustomError) {
	if len(uses) == 0 {
		return nil, lib.EmptyCustomError()
	}
	ids := make([]string, len(uses))
	for i, u := range uses {
		ids[i] = u.AssetID
	}
	assets, cerr := v.d.Assets.GetMany(ctx, ids)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	var errs []string
	for _, u := range uses {
		asset, ok := assets[u.AssetID]
		if !ok {
			errs = append(errs, fmt.Sprintf("asset %s does not exist", u.AssetID))
			continue
		}
		if asset.Type != u.Type {
			errs = append(errs, fmt.Sprintf("asset %s is %s, but it is used as %s", u.AssetID, asset.Type, u.Type))
			continue
		}
		file, cerr := v.d.Files.Stat(ctx, asset.StorageKey)
		if cerr.Code == lib.ErrorCodeNotFound {
			errs = append(errs, fmt.Sprintf("asset %s has not been uploaded", u.AssetID))
			continue
		}
		if cerr.IsNotEmpty() {
			return nil, cerr
		}
		if file.SizeBytes != asset.SizeBytes {
			errs = append(errs, fmt.Sprintf("asset %s: uploaded file is %d bytes, expected %d", u.AssetID, file.SizeBytes, asset.SizeBytes))
		}
	}
	return errs, lib.EmptyCustomError()
}

// deckCheck is the result of checking a deck version, including the draft
// card versions it pins (which a deck submission includes).
type deckCheck struct {
	ValidationResult
	DraftCards []*domain.CardVersion
}

// deck checks a deck version is ready for review. Pinned cards must exist and
// be either published or drafts by actorID (those are validated too and will
// be submitted with the deck). Card order must respect relations, pending
// relations must not form a cycle, and closure gaps are reported as warnings.
func (v validator) deck(ctx lib.CustomContext, actorID string, dv *domain.DeckVersion, pending []*domain.Relation) (*deckCheck, lib.CustomError) {
	res := &deckCheck{}
	if err := dv.Validate(); err != nil {
		res.Errors = append(res.Errors, err.Error())
	}
	tagErrs, cerr := v.tagErrors(ctx, dv.Tags)
	if cerr.IsNotEmpty() {
		return res, cerr
	}
	res.Errors = append(res.Errors, tagErrs...)
	coverErrs, cerr := v.assetErrors(ctx, dv.Assets())
	if cerr.IsNotEmpty() {
		return res, cerr
	}
	for _, e := range coverErrs {
		res.Errors = append(res.Errors, "cover: "+e)
	}

	// Pinned cards.
	pinned, cerr := v.d.Cards.GetCardVersions(ctx, dv.Cards)
	if cerr.IsNotEmpty() {
		return res, cerr
	}
	found := make(map[domain.CardRef]*domain.CardVersion, len(pinned))
	for _, cv := range pinned {
		found[cv.Ref()] = cv
	}
	for _, ref := range dv.Cards {
		cv, ok := found[ref]
		switch {
		case !ok:
			res.Errors = append(res.Errors, fmt.Sprintf("card %s v%d does not exist", ref.CardID, ref.Version))
		case cv.Status == domain.StatusPublished:
		case cv.Status == domain.StatusInReview:
			res.Errors = append(res.Errors, fmt.Sprintf("card %s v%d is already in review in another submission", ref.CardID, ref.Version))
		case cv.CreatedBy != actorID:
			res.Errors = append(res.Errors, fmt.Sprintf("card %s v%d is another author's draft", ref.CardID, ref.Version))
		default:
			res.DraftCards = append(res.DraftCards, cv)
		}
	}
	for _, cv := range res.DraftCards {
		cardRes, cerr := v.card(ctx, cv, nil)
		if cerr.IsNotEmpty() {
			return res, cerr
		}
		for _, e := range cardRes.Errors {
			res.Errors = append(res.Errors, fmt.Sprintf("card %s v%d: %s", cv.CardID, cv.Version, e))
		}
	}

	// Card order and closure, over published plus pending relations.
	cardIDs := dv.CardIDs()
	nodes := make([]domain.NodeRef, len(cardIDs))
	for i, id := range cardIDs {
		nodes[i] = domain.CardNode(id)
	}
	rels, cerr := v.relationsFrom(ctx, nodes, pending)
	if cerr.IsNotEmpty() {
		return res, cerr
	}
	if err := domain.ValidateDeckOrder(cardIDs, rels); err != nil {
		res.Errors = append(res.Errors, err.Error())
	}
	covered, cerr := v.cardsOfRequiredDecks(ctx, dv.DeckID, pending)
	if cerr.IsNotEmpty() {
		return res, cerr
	}
	for _, g := range domain.ClosureGaps(cardIDs, rels, covered) {
		res.ClosureGaps = append(res.ClosureGaps, ClosureGap{CardID: g.CardID, MissingCardID: g.MissingCardID})
	}

	cycleErrs, cerr := v.cycleErrors(ctx, pending)
	if cerr.IsNotEmpty() {
		return res, cerr
	}
	res.Errors = append(res.Errors, cycleErrs...)
	return res, lib.EmptyCustomError()
}

// cardsOfRequiredDecks returns the card ids of the latest published version
// of every deck that deckID requires (published or pending relations).
func (v validator) cardsOfRequiredDecks(ctx lib.CustomContext, deckID string, pending []*domain.Relation) ([]string, lib.CustomError) {
	rels, cerr := v.relationsFrom(ctx, []domain.NodeRef{domain.DeckNode(deckID)}, pending)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	var required []string
	for _, r := range rels {
		def, ok := r.Type.Def()
		if ok && def.OrdersReading && r.From == domain.DeckNode(deckID) && r.To.Kind == domain.NodeDeck {
			required = append(required, r.To.ID)
		}
	}
	if len(required) == 0 {
		return nil, lib.EmptyCustomError()
	}
	decks, cerr := v.d.Decks.ListLatestPublishedDeckVersions(ctx, &repository.PublishedDeckFilter{DeckIDs: required})
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	var cards []string
	for _, d := range decks {
		cards = append(cards, d.CardIDs()...)
	}
	return cards, lib.EmptyCustomError()
}

// track checks a track version is ready for review: its steps are well
// formed, nested tracks are published and never contain this track, no deck
// is reached twice, every deck is published, the reading order respects deck
// requires relations, and pending relations form no cycle.
func (v validator) track(ctx lib.CustomContext, tv *domain.TrackVersion, pending []*domain.Relation) (*ValidationResult, lib.CustomError) {
	res := &ValidationResult{}
	if err := tv.Validate(); err != nil {
		res.Errors = append(res.Errors, err.Error())
	}
	if len(tv.Steps) > 0 {
		published, cerr := v.d.Tracks.ListLatestPublishedTrackVersions(ctx)
		if cerr.IsNotEmpty() {
			return res, cerr
		}
		stepsByTrack := make(map[string][]domain.TrackStep, len(published))
		for _, t := range published {
			if t.TrackID != tv.TrackID { // this track is checked as the draft
				stepsByTrack[t.TrackID] = t.Steps
			}
		}
		decks, err := domain.ExpandTrack(tv.TrackID, tv.Steps, func(id string) ([]domain.TrackStep, bool) {
			steps, ok := stepsByTrack[id]
			return steps, ok
		})
		if err != nil {
			res.Errors = append(res.Errors, err.Error())
		} else if cerr := v.trackDecks(ctx, decks, pending, res); cerr.IsNotEmpty() {
			return res, cerr
		}
	}
	cycleErrs, cerr := v.cycleErrors(ctx, pending)
	if cerr.IsNotEmpty() {
		return res, cerr
	}
	res.Errors = append(res.Errors, cycleErrs...)
	return res, lib.EmptyCustomError()
}

// trackDecks checks every deck of a flattened track is published and the
// order respects requires relations (published plus pending).
func (v validator) trackDecks(ctx lib.CustomContext, decks []string, pending []*domain.Relation, res *ValidationResult) lib.CustomError {
	published, cerr := v.d.Decks.ListLatestPublishedDeckVersions(ctx, &repository.PublishedDeckFilter{DeckIDs: decks})
	if cerr.IsNotEmpty() {
		return cerr
	}
	ok := make(map[string]bool, len(published))
	for _, d := range published {
		ok[d.DeckID] = true
	}
	for _, id := range decks {
		if !ok[id] {
			res.Errors = append(res.Errors, fmt.Sprintf("deck %s has no published version", id))
		}
	}
	nodes := make([]domain.NodeRef, len(decks))
	for i, id := range decks {
		nodes[i] = domain.DeckNode(id)
	}
	rels, cerr := v.relationsFrom(ctx, nodes, pending)
	if cerr.IsNotEmpty() {
		return cerr
	}
	if err := domain.ValidateTrackOrder(decks, rels); err != nil {
		res.Errors = append(res.Errors, err.Error())
	}
	return lib.EmptyCustomError()
}
