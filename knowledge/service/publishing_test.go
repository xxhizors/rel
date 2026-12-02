package service

import (
	"fmt"
	"slices"
	"testing"

	. "github.com/petergtz/pegomock/v4"

	"rel/knowledge/domain"
	"rel/knowledge/repository"
	"rel/pkg/lib"
)

// ---------------------------------------------------------------------------
// Submit: cards
// ---------------------------------------------------------------------------

func TestSubmitCard(t *testing.T) {
	c1, c0 := domain.CardNode("c1"), domain.CardNode("c0")
	e := newEnv(t)
	e.stubCard("c1", "u1", textCard("c1", 1, domain.StatusDraft, "u1"))
	When(e.relations.ListByIDs(anyCtx(), Eq([]string{"r1"}))).ThenReturn([]*domain.Relation{requires("r1", c1, c0, domain.StatusDraft, "u1")}, ok())

	got, cerr := NewPublishingService(e.deps).Submit(e.ctx, &SubmitRequest{Kind: domain.SubjectCard, ID: "c1", RelationIDs: []string{"r1"}})
	requireOK(t, cerr)

	want := []domain.VersionRef{{Kind: domain.SubjectCard, ID: "c1", Version: 1}}
	if !slices.Equal(got.Versions, want) || !slices.Equal(got.RelationIDs, []string{"r1"}) {
		t.Fatalf("result = %+v", got)
	}
	saved := e.savedCardVersions()
	if len(saved) != 1 || saved[0].Status != domain.StatusInReview || saved[0].ContentHash == "" {
		t.Fatalf("card must be saved in review with a content hash: %+v", saved)
	}
	if rels := e.savedRelations(); len(rels) != 1 || rels[0].Status != domain.StatusInReview {
		t.Fatalf("relation must move to in review: %+v", rels)
	}
	events := e.publishedEvents()
	ev, isSubmitted := events[0].(*domain.VersionSubmitted)
	if len(events) != 1 || !isSubmitted || !slices.Equal(ev.Versions, want) || !slices.Equal(ev.RelationIDs, []string{"r1"}) || ev.AuthorID != "u1" {
		t.Fatalf("events = %+v", events)
	}
	if e.tx.calls != 1 {
		t.Fatalf("submit must save in one transaction, got %d", e.tx.calls)
	}
}

func TestSubmitCardRefused(t *testing.T) {
	c1, c0 := domain.CardNode("c1"), domain.CardNode("c0")
	tests := []struct {
		name     string
		user     string
		latest   *domain.CardVersion
		rel      *domain.Relation
		reach    []*domain.Relation // published graph reachable from c0
		wantCode lib.ErrorCode
		wantText string
	}{
		{"not the author", "u2", textCard("c1", 1, domain.StatusDraft, "u1"), nil, nil, lib.ErrorCodeForbidden, "author"},
		{"no draft to submit", "u1", textCard("c1", 1, domain.StatusPublished, "u1"), nil, nil, lib.ErrorCodeUnprocessableEntity, "no draft"},
		{"incomplete draft", "u1", &domain.CardVersion{CardID: "c1", Version: 1, Status: domain.StatusDraft, CreatedBy: "u1"}, nil, nil,
			lib.ErrorCodeInvalidRequest, "at least one media item"},
		{"relation of another author", "u1", textCard("c1", 1, domain.StatusDraft, "u1"), requires("r1", c1, c0, domain.StatusDraft, "u2"), nil,
			lib.ErrorCodeForbidden, "another author"},
		{"relation already published", "u1", textCard("c1", 1, domain.StatusDraft, "u1"), requires("r1", c1, c0, domain.StatusPublished, "u1"), nil,
			lib.ErrorCodeUnprocessableEntity, "already published"},
		{"relation would close a cycle", "u1", textCard("c1", 1, domain.StatusDraft, "u1"), requires("r1", c1, c0, domain.StatusDraft, "u1"),
			[]*domain.Relation{requires("p1", c0, c1, domain.StatusPublished, "u9")}, lib.ErrorCodeInvalidRequest, "cycle"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			e.stubCard("c1", "u1", tt.latest)
			var ids []string
			if tt.rel != nil {
				ids = []string{"r1"}
				When(e.relations.ListByIDs(anyCtx(), Eq(ids))).ThenReturn([]*domain.Relation{tt.rel}, ok())
				When(e.graph.ReachableFrom(anyCtx(), Eq(c0), Eq(domain.RelationRequires))).ThenReturn(tt.reach, ok())
			}
			_, cerr := NewPublishingService(e.deps).Submit(e.as(tt.user), &SubmitRequest{Kind: domain.SubjectCard, ID: "c1", RelationIDs: ids})
			requireCode(t, cerr, tt.wantCode)
			requireContains(t, cerr, tt.wantText)
			if n := len(e.savedCardVersions()); n != 0 {
				t.Fatalf("nothing may be saved, saved %d", n)
			}
			if n := len(e.publishedEvents()); n != 0 {
				t.Fatalf("no event may be published, got %d", n)
			}
		})
	}
}

func TestSubmitRetryRepublishesWithoutSaving(t *testing.T) {
	e := newEnv(t)
	e.stubCard("c1", "u1", textCard("c1", 1, domain.StatusInReview, "u1"))
	got, cerr := NewPublishingService(e.deps).Submit(e.ctx, &SubmitRequest{Kind: domain.SubjectCard, ID: "c1"})
	requireOK(t, cerr)
	if len(got.Versions) != 1 || got.Versions[0].Version != 1 {
		t.Fatalf("result = %+v", got)
	}
	if n := len(e.savedCardVersions()); n != 0 {
		t.Fatalf("a retry must not save again, saved %d", n)
	}
	if n := len(e.publishedEvents()); n != 1 {
		t.Fatalf("a retry publishes the event again, got %d", n)
	}
}

func TestSubmitEventFailureIsReported(t *testing.T) {
	e := newEnv(t)
	e.stubCard("c1", "u1", textCard("c1", 1, domain.StatusDraft, "u1"))
	When(e.events.Publish(anyCtx(), Any[interface{}]())).ThenReturn(lib.CustomError{Code: "BrokerDown", Error: fmt.Errorf("down")})
	_, cerr := NewPublishingService(e.deps).Submit(e.ctx, &SubmitRequest{Kind: domain.SubjectCard, ID: "c1"})
	requireCode(t, cerr, "BrokerDown")
}

// ---------------------------------------------------------------------------
// Submit: decks and tracks
// ---------------------------------------------------------------------------

func deckWith(cards ...domain.CardRef) *domain.DeckVersion {
	return &domain.DeckVersion{DeckID: "d1", Version: 1, Status: domain.StatusDraft, Title: "Replication", Cards: cards, CreatedBy: "u1"}
}

func TestSubmitDeckIncludesItsDraftCards(t *testing.T) {
	e := newEnv(t)
	draft := textCard("c1", 1, domain.StatusDraft, "u1")
	published := textCard("c2", 2, domain.StatusPublished, "u9")
	e.stubDeck("d1", "u1", deckWith(draft.Ref(), published.Ref()))
	When(e.cards.GetCardVersions(anyCtx(), Any[[]domain.CardRef]())).ThenReturn([]*domain.CardVersion{draft, published}, ok())

	got, cerr := NewPublishingService(e.deps).Submit(e.ctx, &SubmitRequest{Kind: domain.SubjectDeck, ID: "d1"})
	requireOK(t, cerr)

	want := []domain.VersionRef{{Kind: domain.SubjectDeck, ID: "d1", Version: 1}, {Kind: domain.SubjectCard, ID: "c1", Version: 1}}
	if !slices.Equal(got.Versions, want) {
		t.Fatalf("versions = %+v, want %+v", got.Versions, want)
	}
	cards := e.savedCardVersions()
	if len(cards) != 1 || cards[0].CardID != "c1" || cards[0].Status != domain.StatusInReview || cards[0].ContentHash == "" {
		t.Fatalf("only the draft card is submitted, with a hash: %+v", cards)
	}
	decks := e.savedDeckVersions()
	if len(decks) != 1 || decks[0].Status != domain.StatusInReview || decks[0].ContentHash == "" {
		t.Fatalf("deck saved = %+v", decks)
	}
}

func TestSubmitDeckRefused(t *testing.T) {
	c1, c2 := domain.CardNode("c1"), domain.CardNode("c2")
	tests := []struct {
		name     string
		cards    []*domain.CardVersion
		listFrom []*domain.Relation
		wantText string
	}{
		{"another author's draft card", []*domain.CardVersion{textCard("c1", 1, domain.StatusDraft, "u2")}, nil, "another author's draft"},
		{"card already in review elsewhere", []*domain.CardVersion{textCard("c1", 1, domain.StatusInReview, "u1")}, nil, "already in review"},
		{"pinned card does not exist", nil, nil, "does not exist"},
		{"card order breaks requires", []*domain.CardVersion{textCard("c1", 1, domain.StatusPublished, "u1"), textCard("c2", 1, domain.StatusPublished, "u1")},
			[]*domain.Relation{requires("p1", c1, c2, domain.StatusPublished, "u1")}, "cannot come before"},
		{"included draft card is incomplete", []*domain.CardVersion{{CardID: "c1", Version: 1, Status: domain.StatusDraft, CreatedBy: "u1"}}, nil, "card c1 v1: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			refs := []domain.CardRef{{CardID: "c1", Version: 1}}
			if len(tt.cards) == 2 {
				refs = append(refs, domain.CardRef{CardID: "c2", Version: 1})
			}
			e.stubDeck("d1", "u1", deckWith(refs...))
			When(e.cards.GetCardVersions(anyCtx(), Any[[]domain.CardRef]())).ThenReturn(tt.cards, ok())
			When(e.relations.ListFrom(anyCtx(), Any[[]domain.NodeRef]())).ThenReturn(tt.listFrom, ok())
			_, cerr := NewPublishingService(e.deps).Submit(e.ctx, &SubmitRequest{Kind: domain.SubjectDeck, ID: "d1"})
			requireCode(t, cerr, lib.ErrorCodeInvalidRequest)
			requireContains(t, cerr, tt.wantText)
			if n := len(e.savedDeckVersions()); n != 0 {
				t.Fatalf("nothing may be saved, saved %d", n)
			}
		})
	}
}

func TestValidateDeckReportsClosureGapsAsWarnings(t *testing.T) {
	e := newEnv(t)
	c1 := textCard("c1", 1, domain.StatusPublished, "u1")
	e.stubDeck("d1", "u1", deckWith(c1.Ref()))
	When(e.cards.GetCardVersions(anyCtx(), Any[[]domain.CardRef]())).ThenReturn([]*domain.CardVersion{c1}, ok())
	// c1 requires c9, which the deck neither teaches nor gets from a required deck.
	When(e.relations.ListFrom(anyCtx(), Any[[]domain.NodeRef]())).ThenReturn([]*domain.Relation{
		requires("p1", domain.CardNode("c1"), domain.CardNode("c9"), domain.StatusPublished, "u1"),
	}, ok())
	res, cerr := NewDeckService(e.deps).ValidateDeck(e.ctx, "d1", 0)
	requireOK(t, cerr)
	if !res.OK() || len(res.ClosureGaps) != 1 || res.ClosureGaps[0] != (ClosureGap{CardID: "c1", MissingCardID: "c9"}) {
		t.Fatalf("result = %+v", res)
	}
}

func TestSubmitTrack(t *testing.T) {
	d1, d2 := domain.DeckNode("d1"), domain.DeckNode("d2")
	track := func(steps ...domain.TrackStep) *domain.TrackVersion {
		return &domain.TrackVersion{TrackID: "t1", Version: 1, Status: domain.StatusDraft, Title: "DS", Steps: steps, CreatedBy: "u1"}
	}
	published := []*domain.DeckVersion{
		{DeckID: "d1", Version: 1, Status: domain.StatusPublished},
		{DeckID: "d2", Version: 3, Status: domain.StatusPublished},
		{DeckID: "d3", Version: 1, Status: domain.StatusPublished},
	}
	submit := func(e *env) lib.CustomError {
		_, cerr := NewPublishingService(e.deps).Submit(e.ctx, &SubmitRequest{Kind: domain.SubjectTrack, ID: "t1"})
		return cerr
	}

	t.Run("accepted", func(t *testing.T) {
		e := newEnv(t)
		e.stubTrack("t1", "u1", track(domain.DeckStep("d1"), domain.DeckStep("d2")))
		When(e.decks.ListLatestPublishedDeckVersions(anyCtx(), Any[*repository.PublishedDeckFilter]())).ThenReturn(published, ok())
		When(e.relations.ListFrom(anyCtx(), Any[[]domain.NodeRef]())).ThenReturn([]*domain.Relation{requires("p1", d2, d1, domain.StatusPublished, "u1")}, ok())
		requireOK(t, submit(e))
		_, saved := e.tracks.VerifyWasCalledOnce().SaveTrackVersion(anyCtx(), Any[*domain.TrackVersion]()).GetCapturedArguments()
		if saved.Status != domain.StatusInReview || saved.ContentHash == "" {
			t.Fatalf("track saved = %+v", saved)
		}
	})
	t.Run("steps need no relation to the step before", func(t *testing.T) {
		e := newEnv(t)
		e.stubTrack("t1", "u1", track(domain.DeckStep("d1"), domain.DeckStep("d2")))
		When(e.decks.ListLatestPublishedDeckVersions(anyCtx(), Any[*repository.PublishedDeckFilter]())).ThenReturn(published, ok())
		requireOK(t, submit(e))
	})
	t.Run("order against a requires relation", func(t *testing.T) {
		e := newEnv(t)
		e.stubTrack("t1", "u1", track(domain.DeckStep("d2"), domain.DeckStep("d1")))
		When(e.decks.ListLatestPublishedDeckVersions(anyCtx(), Any[*repository.PublishedDeckFilter]())).ThenReturn(published, ok())
		When(e.relations.ListFrom(anyCtx(), Any[[]domain.NodeRef]())).ThenReturn([]*domain.Relation{requires("p1", d2, d1, domain.StatusPublished, "u1")}, ok())
		cerr := submit(e)
		requireCode(t, cerr, lib.ErrorCodeInvalidRequest)
		requireContains(t, cerr, "d1 must come first")
	})
	t.Run("deck not published", func(t *testing.T) {
		e := newEnv(t)
		e.stubTrack("t1", "u1", track(domain.DeckStep("d1"), domain.DeckStep("d2")))
		When(e.decks.ListLatestPublishedDeckVersions(anyCtx(), Any[*repository.PublishedDeckFilter]())).ThenReturn(published[:1], ok())
		cerr := submit(e)
		requireCode(t, cerr, lib.ErrorCodeInvalidRequest)
		requireContains(t, cerr, "deck d2 has no published version")
	})
	t.Run("nested track", func(t *testing.T) {
		e := newEnv(t)
		e.stubTrack("t1", "u1", track(domain.DeckStep("d1"), domain.TrackStepOf("t2")))
		When(e.tracks.ListLatestPublishedTrackVersions(anyCtx())).ThenReturn([]*domain.TrackVersion{
			{TrackID: "t2", Version: 1, Status: domain.StatusPublished, Steps: []domain.TrackStep{domain.DeckStep("d2"), domain.DeckStep("d3")}},
		}, ok())
		When(e.decks.ListLatestPublishedDeckVersions(anyCtx(), Eq(&repository.PublishedDeckFilter{DeckIDs: []string{"d1", "d2", "d3"}}))).ThenReturn(published, ok())
		// d1 requires d3, which only comes later inside the nested track.
		When(e.relations.ListFrom(anyCtx(), Any[[]domain.NodeRef]())).ThenReturn([]*domain.Relation{requires("p1", d1, domain.DeckNode("d3"), domain.StatusPublished, "u1")}, ok())
		cerr := submit(e)
		requireContains(t, cerr, "d3 must come first")
	})
	t.Run("nested track not published", func(t *testing.T) {
		e := newEnv(t)
		e.stubTrack("t1", "u1", track(domain.TrackStepOf("t9")))
		cerr := submit(e)
		requireContains(t, cerr, "track t9 has no published version")
	})
	t.Run("a track that contains itself through another", func(t *testing.T) {
		e := newEnv(t)
		e.stubTrack("t1", "u1", track(domain.TrackStepOf("t2")))
		When(e.tracks.ListLatestPublishedTrackVersions(anyCtx())).ThenReturn([]*domain.TrackVersion{
			{TrackID: "t2", Version: 1, Status: domain.StatusPublished, Steps: []domain.TrackStep{domain.TrackStepOf("t1")}},
		}, ok())
		cerr := submit(e)
		requireContains(t, cerr, "track t1 contains itself")
	})
}

// ---------------------------------------------------------------------------
// ApplyDecision
// ---------------------------------------------------------------------------

const decidedAt int64 = 1_700_000_500

func decisionEnv(t *testing.T, status domain.VersionStatus) *env {
	e := newEnv(t)
	card := textCard("c1", 1, status, "u1")
	card.Tags = []string{"raft"}
	deck := &domain.DeckVersion{DeckID: "d1", Version: 1, Status: status, ContentHash: "sha256:d", Title: "Replication", Cards: []domain.CardRef{card.Ref()}}
	if status == domain.StatusDraft {
		deck.ContentHash, card.ContentHash = "", ""
	}
	e.stubCard("c1", "u1", card)
	e.stubDeck("d1", "u1", deck)
	When(e.relations.ListByIDs(anyCtx(), Eq([]string{"r1"}))).ThenReturn([]*domain.Relation{
		requires("r1", domain.CardNode("c1"), domain.CardNode("c0"), status, "u1"),
	}, ok())
	When(e.tags.List(anyCtx())).ThenReturn([]*domain.Tag{{Slug: "raft", Name: "Raft"}, {Slug: "cap", Name: "CAP"}}, ok())
	return e
}

func decision(outcome DecisionOutcome) *ApplyDecisionRequest {
	return &ApplyDecisionRequest{
		Outcome:     outcome,
		Versions:    []domain.VersionRef{{Kind: domain.SubjectDeck, ID: "d1", Version: 1}, {Kind: domain.SubjectCard, ID: "c1", Version: 1}},
		RelationIDs: []string{"r1"},
		DecidedAt:   decidedAt,
	}
}

func (e *env) verifyGraphWritten(times InvocationCountMatcher) {
	e.graph.VerifyWasCalled(times).UpsertTag(anyCtx(), Eq(&domain.Tag{Slug: "raft", Name: "Raft"}))
	e.graph.VerifyWasCalled(Never()).UpsertTag(anyCtx(), Eq(&domain.Tag{Slug: "cap", Name: "CAP"}))
	e.graph.VerifyWasCalled(times).UpsertCard(anyCtx(), Any[*domain.Card]())
	e.graph.VerifyWasCalled(times).UpsertCardVersion(anyCtx(), Any[*domain.CardVersion]())
	e.graph.VerifyWasCalled(times).UpsertDeck(anyCtx(), Any[*domain.Deck]())
	e.graph.VerifyWasCalled(times).UpsertDeckVersion(anyCtx(), Any[*domain.DeckVersion]())
	e.graph.VerifyWasCalled(times).UpsertRelation(anyCtx(), Any[*domain.Relation]())
}

func TestApplyDecisionApprove(t *testing.T) {
	e := decisionEnv(t, domain.StatusInReview)
	requireOK(t, NewPublishingService(e.deps).ApplyDecision(e.ctx, decision(OutcomeApprove)))

	cards, decks, rels := e.savedCardVersions(), e.savedDeckVersions(), e.savedRelations()
	if len(cards) != 1 || cards[0].Status != domain.StatusPublished || cards[0].PublishedAt != decidedAt {
		t.Fatalf("card = %+v", cards)
	}
	if len(decks) != 1 || decks[0].Status != domain.StatusPublished || decks[0].PublishedAt != decidedAt {
		t.Fatalf("deck = %+v", decks)
	}
	if len(rels) != 1 || rels[0].Status != domain.StatusPublished {
		t.Fatalf("relation = %+v", rels)
	}
	e.verifyGraphWritten(Once())
	_, written := e.graph.VerifyWasCalledOnce().UpsertCardVersion(anyCtx(), Any[*domain.CardVersion]()).GetCapturedArguments()
	if written.Status != domain.StatusPublished {
		t.Fatalf("graph must receive the published version: %+v", written)
	}
	events := e.publishedEvents()
	if len(events) != 2 {
		t.Fatalf("events = %+v", events)
	}
	if ev, isCard := events[0].(*domain.CardVersionPublished); !isCard || ev.Card != (domain.CardRef{CardID: "c1", Version: 1}) || ev.PublishedAt != decidedAt {
		t.Fatalf("first event = %+v", events[0])
	}
	if _, isDeck := events[1].(*domain.DeckVersionPublished); !isDeck {
		t.Fatalf("second event = %+v", events[1])
	}
}

func TestApplyDecisionApproveRetryRewritesTheGraph(t *testing.T) {
	e := decisionEnv(t, domain.StatusPublished)
	requireOK(t, NewPublishingService(e.deps).ApplyDecision(e.ctx, decision(OutcomeApprove)))
	if n := len(e.savedCardVersions()) + len(e.savedDeckVersions()) + len(e.savedRelations()); n != 0 {
		t.Fatalf("already published: MongoDB must not be written again, saved %d", n)
	}
	e.verifyGraphWritten(Once())
	if n := len(e.publishedEvents()); n != 2 {
		t.Fatalf("events are published again on retry, got %d", n)
	}
}

func TestApplyDecisionGraphFailureIsReported(t *testing.T) {
	e := decisionEnv(t, domain.StatusInReview)
	When(e.graph.UpsertDeckVersion(anyCtx(), Any[*domain.DeckVersion]())).ThenReturn(lib.CustomError{Code: repository.ErrCodeGraphError, Error: fmt.Errorf("neo4j down")})
	requireCode(t, NewPublishingService(e.deps).ApplyDecision(e.ctx, decision(OutcomeApprove)), repository.ErrCodeGraphError)
	if n := len(e.savedCardVersions()); n != 1 {
		t.Fatalf("MongoDB is written before the graph, saved %d", n)
	}
	if n := len(e.publishedEvents()); n != 0 {
		t.Fatalf("no events until the graph is written, got %d", n)
	}
}

func TestApplyDecisionReject(t *testing.T) {
	e := decisionEnv(t, domain.StatusInReview)
	requireOK(t, NewPublishingService(e.deps).ApplyDecision(e.ctx, decision(OutcomeReject)))
	cards, decks := e.savedCardVersions(), e.savedDeckVersions()
	if len(cards) != 1 || cards[0].Status != domain.StatusDraft || cards[0].PublishedAt != 0 || len(decks) != 1 || decks[0].Status != domain.StatusDraft {
		t.Fatalf("rejected versions must return to draft: %+v %+v", cards, decks)
	}
	e.verifyGraphWritten(Never())
	if n := len(e.publishedEvents()); n != 0 {
		t.Fatalf("no events on reject, got %d", n)
	}
}

func TestApplyDecisionRefused(t *testing.T) {
	t.Run("approve a draft", func(t *testing.T) {
		e := decisionEnv(t, domain.StatusDraft)
		cerr := NewPublishingService(e.deps).ApplyDecision(e.ctx, decision(OutcomeApprove))
		requireCode(t, cerr, lib.ErrorCodeUnprocessableEntity)
		e.verifyGraphWritten(Never())
	})
	t.Run("reject something published", func(t *testing.T) {
		e := decisionEnv(t, domain.StatusPublished)
		requireCode(t, NewPublishingService(e.deps).ApplyDecision(e.ctx, decision(OutcomeReject)), lib.ErrorCodeUnprocessableEntity)
	})
	t.Run("unknown outcome", func(t *testing.T) {
		e := newEnv(t)
		requireCode(t, NewPublishingService(e.deps).ApplyDecision(e.ctx, &ApplyDecisionRequest{Outcome: "maybe", Versions: decision(OutcomeApprove).Versions}), lib.ErrorCodeInvalidRequest)
	})
	t.Run("missing relation", func(t *testing.T) {
		e := decisionEnv(t, domain.StatusInReview)
		req := decision(OutcomeApprove)
		req.RelationIDs = []string{"r1", "r2"}
		When(e.relations.ListByIDs(anyCtx(), Eq(req.RelationIDs))).ThenReturn([]*domain.Relation{requires("r1", domain.CardNode("c1"), domain.CardNode("c0"), domain.StatusInReview, "u1")}, ok())
		requireCode(t, NewPublishingService(e.deps).ApplyDecision(e.ctx, req), lib.ErrorCodeInvalidRequest)
	})
}

// ---------------------------------------------------------------------------
// Reading
// ---------------------------------------------------------------------------

func TestGetPublishedDeck(t *testing.T) {
	t.Run("not published", func(t *testing.T) {
		e := newEnv(t)
		_, cerr := NewReadingService(e.deps).GetPublishedDeck(e.ctx, "d1")
		requireCode(t, cerr, lib.ErrorCodeNotFound)
	})
	t.Run("deck with its cards", func(t *testing.T) {
		e := newEnv(t)
		c1, c2 := textCard("c1", 1, domain.StatusPublished, "u1"), textCard("c2", 4, domain.StatusPublished, "u1")
		dv := &domain.DeckVersion{DeckID: "d1", Version: 2, Status: domain.StatusPublished, Cards: []domain.CardRef{c2.Ref(), c1.Ref()}}
		When(e.decks.ListLatestPublishedDeckVersions(anyCtx(), Eq(&repository.PublishedDeckFilter{DeckIDs: []string{"d1"}}))).ThenReturn([]*domain.DeckVersion{dv}, ok())
		When(e.cards.GetCardVersions(anyCtx(), Eq(dv.Cards))).ThenReturn([]*domain.CardVersion{c2, c1}, ok())
		got, cerr := NewReadingService(e.deps).GetPublishedDeck(e.ctx, "d1")
		requireOK(t, cerr)
		if got.Deck.Version != 2 || len(got.Cards) != 2 || got.Cards[0].CardID != "c2" {
			t.Fatalf("got %+v", got)
		}
		if got.Stats != (DeckStats{CardCount: 2, EstimatedMinutes: 1}) {
			t.Fatalf("two short cards take a minute: %+v", got.Stats)
		}
	})
}

func TestGetPublishedTrack(t *testing.T) {
	e := newEnv(t)
	c1, c2, c3 := textCard("c1", 1, domain.StatusPublished, "u1"), textCard("c2", 1, domain.StatusPublished, "u1"), textCard("c3", 1, domain.StatusPublished, "u1")
	c3.TimeOverrideSeconds = 150
	When(e.tracks.ListLatestPublishedTrackVersions(anyCtx())).ThenReturn([]*domain.TrackVersion{
		{TrackID: "series", Version: 1, Status: domain.StatusPublished, Title: "Replication", Steps: []domain.TrackStep{domain.DeckStep("d2"), domain.DeckStep("d3")}},
		{TrackID: "path", Version: 2, Status: domain.StatusPublished, Title: "Distributed systems", Steps: []domain.TrackStep{domain.DeckStep("d1"), domain.TrackStepOf("series")}},
	}, ok())
	When(e.decks.ListLatestPublishedDeckVersions(anyCtx(), Any[*repository.PublishedDeckFilter]())).ThenReturn([]*domain.DeckVersion{
		{DeckID: "d1", Version: 1, Status: domain.StatusPublished, Cards: []domain.CardRef{c1.Ref()}},
		{DeckID: "d2", Version: 5, Status: domain.StatusPublished, Cards: []domain.CardRef{c2.Ref()}},
		{DeckID: "d3", Version: 1, Status: domain.StatusPublished, Cards: []domain.CardRef{c3.Ref()}},
	}, ok())
	When(e.cards.GetCardVersions(anyCtx(), Any[[]domain.CardRef]())).ThenReturn([]*domain.CardVersion{c1, c2, c3}, ok())

	got, cerr := NewReadingService(e.deps).GetPublishedTrack(e.ctx, "path")
	requireOK(t, cerr)
	if got.Track.Version != 2 || len(got.Steps) != 2 || got.Steps[0].Deck.Deck.DeckID != "d1" || got.Steps[1].Track.Track.TrackID != "series" {
		t.Fatalf("steps resolved in order, nested track as a summary: %+v", got.Steps)
	}
	if got.Stats != (TrackStats{DeckCount: 3, EstimatedMinutes: 1 + 1 + 3}) {
		t.Fatalf("stats count every deck, nested ones included: %+v", got.Stats)
	}
	if got.Steps[1].Track.Stats != (TrackStats{DeckCount: 2, EstimatedMinutes: 4}) {
		t.Fatalf("nested track stats = %+v", got.Steps[1].Track.Stats)
	}

	list, cerr := NewReadingService(e.deps).ListPublishedTracks(e.ctx)
	requireOK(t, cerr)
	if len(list) != 2 || list[0].Track.TrackID != "series" {
		t.Fatalf("every published track, in repository order: %+v", list)
	}
	_, cerr = NewReadingService(e.deps).GetPublishedTrack(e.ctx, "nope")
	requireCode(t, cerr, lib.ErrorCodeNotFound)
}

func TestListPublishedDecksComputesStats(t *testing.T) {
	e := newEnv(t)
	c1, c2, c3 := textCard("c1", 1, domain.StatusPublished, "u1"), textCard("c2", 1, domain.StatusPublished, "u1"), textCard("c3", 1, domain.StatusPublished, "u1")
	c3.TimeOverrideSeconds = 150
	d1 := &domain.DeckVersion{DeckID: "d1", Version: 1, Status: domain.StatusPublished, Cards: []domain.CardRef{c1.Ref(), c2.Ref()}}
	d2 := &domain.DeckVersion{DeckID: "d2", Version: 1, Status: domain.StatusPublished, Cards: []domain.CardRef{c1.Ref(), c3.Ref(), c2.Ref()}}
	When(e.decks.ListLatestPublishedDeckVersions(anyCtx(), Eq(&repository.PublishedDeckFilter{Tag: "databases"}))).ThenReturn([]*domain.DeckVersion{d1, d2}, ok())
	When(e.cards.GetCardVersions(anyCtx(), Any[[]domain.CardRef]())).ThenReturn([]*domain.CardVersion{c1, c2, c3}, ok())

	list, cerr := NewReadingService(e.deps).ListPublishedDecks(e.ctx, "databases")
	requireOK(t, cerr)
	if len(list) != 2 || list[0].Deck.DeckID != "d1" {
		t.Fatalf("list = %+v", list)
	}
	if list[0].Stats != (DeckStats{CardCount: 2, EstimatedMinutes: 1}) || list[1].Stats != (DeckStats{CardCount: 3, EstimatedMinutes: 3}) {
		t.Fatalf("stats per deck, reused cards counted in each, the creator's override included: %+v %+v", list[0].Stats, list[1].Stats)
	}
	e.cards.VerifyWasCalledOnce().GetCardVersions(anyCtx(), Any[[]domain.CardRef]())
}

func TestReadersDoNotSeeHowContentWasCreated(t *testing.T) {
	e := newEnv(t)
	ai := &domain.Generation{Auto: true, Metadata: map[string]string{"model": "m"}}
	card := textCard("c1", 1, domain.StatusPublished, "u1")
	card.Provenance = &domain.Provenance{Generation: ai, Citations: []*domain.Citation{{SourceID: "s1", Locator: "§1"}}}
	dv := &domain.DeckVersion{DeckID: "d1", Version: 1, Status: domain.StatusPublished, Cards: []domain.CardRef{card.Ref()}, Generation: ai}
	When(e.decks.ListLatestPublishedDeckVersions(anyCtx(), Any[*repository.PublishedDeckFilter]())).ThenReturn([]*domain.DeckVersion{dv}, ok())
	When(e.cards.GetCardVersions(anyCtx(), Any[[]domain.CardRef]())).ThenReturn([]*domain.CardVersion{card}, ok())

	got, cerr := NewReadingService(e.deps).GetPublishedDeck(e.ctx, "d1")
	requireOK(t, cerr)
	if got.Deck.Generation != nil || got.Cards[0].Provenance.Generation != nil {
		t.Fatalf("generation leaked to readers: %+v / %+v", got.Deck.Generation, got.Cards[0].Provenance.Generation)
	}
	if len(got.Cards[0].Provenance.Citations) != 1 {
		t.Fatal("citations stay visible to readers")
	}
	if card.Provenance.Generation == nil || dv.Generation == nil {
		t.Fatal("hiding must not modify the stored versions")
	}
	list, cerr := NewReadingService(e.deps).ListPublishedDecks(e.ctx, "")
	requireOK(t, cerr)
	if list[0].Deck.Generation != nil {
		t.Fatal("generation leaked in the deck list")
	}
}

func TestServicesNeverModifyWhatRepositoriesReturn(t *testing.T) {
	t.Run("update draft", func(t *testing.T) {
		e := newEnv(t)
		latest := textCard("c1", 1, domain.StatusDraft, "u1")
		e.stubCard("c1", "u1", latest)
		_, cerr := NewCardService(e.deps).UpdateCardDraft(e.ctx, "c1", &CardDraftContent{MediaItems: []*domain.MediaItem{{ID: "t1", Type: domain.MediaText, Text: &domain.TextContent{Markdown: "changed"}}}})
		requireOK(t, cerr)
		if latest.MediaItems[0].Text.Markdown != "idea c1" {
			t.Fatalf("the stored version was modified: %+v", latest.MediaItems[0])
		}
	})
	t.Run("submit", func(t *testing.T) {
		e := newEnv(t)
		latest := textCard("c1", 1, domain.StatusDraft, "u1")
		e.stubCard("c1", "u1", latest)
		_, cerr := NewPublishingService(e.deps).Submit(e.ctx, &SubmitRequest{Kind: domain.SubjectCard, ID: "c1"})
		requireOK(t, cerr)
		if latest.Status != domain.StatusDraft || latest.ContentHash != "" {
			t.Fatalf("the stored version was modified: %+v", latest)
		}
	})
	t.Run("apply decision", func(t *testing.T) {
		e := decisionEnv(t, domain.StatusInReview)
		stored, _ := e.cards.GetCardVersion(e.ctx, "c1", 1)
		requireOK(t, NewPublishingService(e.deps).ApplyDecision(e.ctx, decision(OutcomeApprove)))
		if stored.Status != domain.StatusInReview || stored.PublishedAt != 0 {
			t.Fatalf("the stored version was modified: %+v", stored)
		}
	})
}

func TestDeckCover(t *testing.T) {
	cover := &domain.MediaAsset{ID: "a1", Type: domain.MediaImage, StorageKey: "assets/a1", SizeBytes: 10, SHA256: "abc"}
	deck := func() *domain.DeckVersion {
		d := deckWith(textCard("c2", 2, domain.StatusPublished, "u9").Ref())
		d.CoverAssetID = "a1"
		return d
	}
	setup := func(t *testing.T, asset *domain.MediaAsset, uploaded bool) *env {
		e := newEnv(t)
		e.stubDeck("d1", "u1", deck())
		When(e.cards.GetCardVersions(anyCtx(), Any[[]domain.CardRef]())).ThenReturn([]*domain.CardVersion{textCard("c2", 2, domain.StatusPublished, "u9")}, ok())
		found := map[string]*domain.MediaAsset{}
		if asset != nil {
			found[asset.ID] = asset
		}
		When(e.assets.GetMany(anyCtx(), Any[[]string]())).ThenReturn(found, ok())
		if uploaded {
			When(e.files.Stat(anyCtx(), Eq("assets/a1"))).ThenReturn(&repository.StoredFile{SizeBytes: 10}, ok())
		} else {
			When(e.files.Stat(anyCtx(), Eq("assets/a1"))).ThenReturn(nil, lib.NewCustomErrorWithError(e.ctx, lib.ErrorCodeNotFound, "none"))
		}
		return e
	}
	submit := func(e *env) lib.CustomError {
		_, cerr := NewPublishingService(e.deps).Submit(e.ctx, &SubmitRequest{Kind: domain.SubjectDeck, ID: "d1"})
		return cerr
	}

	t.Run("an uploaded image is hashed into the deck", func(t *testing.T) {
		e := setup(t, cover, true)
		requireOK(t, submit(e))
		withCover := e.savedDeckVersions()[0].ContentHash
		e2 := setup(t, &domain.MediaAsset{ID: "a1", Type: domain.MediaImage, StorageKey: "assets/a1", SizeBytes: 10, SHA256: "other"}, true)
		requireOK(t, submit(e2))
		if withCover == e2.savedDeckVersions()[0].ContentHash {
			t.Fatal("a different cover file gives a different deck hash")
		}
	})
	t.Run("not uploaded", func(t *testing.T) {
		requireContains(t, submit(setup(t, cover, false)), "cover: asset a1 has not been uploaded")
	})
	t.Run("not an image", func(t *testing.T) {
		video := *cover
		video.Type = domain.MediaVideo
		requireContains(t, submit(setup(t, &video, true)), "cover: asset a1 is video, but it is used as image")
	})
	t.Run("missing", func(t *testing.T) {
		requireContains(t, submit(setup(t, nil, true)), "cover: asset a1 does not exist")
	})
}

func TestGetMediaURLs(t *testing.T) {
	e := newEnv(t)
	When(e.assets.GetMany(anyCtx(), Any[[]string]())).ThenReturn(map[string]*domain.MediaAsset{
		"a1": {ID: "a1", Type: domain.MediaImage, StorageKey: "assets/a1"},
	}, ok())
	When(e.files.DownloadURL(anyCtx(), Eq("assets/a1"), Eq(MediaURLTTL))).ThenReturn("https://media/a1?sig", ok())
	got, cerr := NewAssetService(e.deps).GetMediaURLs(e.ctx, []string{"a1", "unknown"})
	requireOK(t, cerr)
	if len(got.URLs) != 1 || got.URLs["a1"] != "https://media/a1?sig" || got.ExpiresAt == 0 {
		t.Fatalf("one signed URL per existing asset: %+v", got)
	}
	empty, cerr := NewAssetService(e.deps).GetMediaURLs(e.ctx, nil)
	requireOK(t, cerr)
	if len(empty.URLs) != 0 {
		t.Fatal("no ids, no URLs")
	}
}

func TestPublishedDeckFurtherReading(t *testing.T) {
	e := newEnv(t)
	c1, c2 := textCard("c1", 1, domain.StatusPublished, "u1"), textCard("c2", 1, domain.StatusPublished, "u1")
	dv := &domain.DeckVersion{DeckID: "news", Version: 1, Status: domain.StatusPublished, Cards: []domain.CardRef{c1.Ref(), c2.Ref()}}
	When(e.decks.ListLatestPublishedDeckVersions(anyCtx(), Eq(&repository.PublishedDeckFilter{DeckIDs: []string{"news"}}))).ThenReturn([]*domain.DeckVersion{dv}, ok())
	When(e.cards.GetCardVersions(anyCtx(), Any[[]domain.CardRef]())).ThenReturn([]*domain.CardVersion{c1, c2}, ok())
	link := func(id, from, to string, status domain.VersionStatus) *domain.Relation {
		return &domain.Relation{ID: id, From: domain.CardNode(from), To: domain.DeckNode(to), Type: domain.RelationSeeAlso, Status: status}
	}
	When(e.relations.ListFrom(anyCtx(), Any[[]domain.NodeRef]())).ThenReturn([]*domain.Relation{
		link("r2", "c2", "bills", domain.StatusPublished),
		link("r1", "c1", "bills", domain.StatusPublished),
		link("r3", "c1", "draft-deck", domain.StatusPublished),
		link("r4", "c1", "other", domain.StatusDraft),
		link("r5", "c1", "news", domain.StatusPublished),
		requires("r6", domain.CardNode("c2"), domain.CardNode("c1"), domain.StatusPublished, "u1"),
	}, ok())
	When(e.decks.ListLatestPublishedDeckVersions(anyCtx(), Eq(&repository.PublishedDeckFilter{DeckIDs: []string{"bills", "bills", "draft-deck"}}))).
		ThenReturn([]*domain.DeckVersion{{DeckID: "bills", Version: 2, Title: "India's 2026 delimitation bills", Status: domain.StatusPublished}}, ok())

	got, cerr := NewReadingService(e.deps).GetPublishedDeck(e.ctx, "news")
	requireOK(t, cerr)
	if len(got.FurtherReading) != 2 || got.FurtherReading[0].CardID != "c1" || got.FurtherReading[1].CardID != "c2" ||
		got.FurtherReading[0].DeckTitle != "India's 2026 delimitation bills" {
		t.Fatalf("published links to published decks, in card order: %+v", got.FurtherReading)
	}
}
