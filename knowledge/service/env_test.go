package service

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	. "github.com/petergtz/pegomock/v4"

	"rel/knowledge/domain"
	"rel/knowledge/repository"
	"rel/pkg/lib"
)

// env is a test environment: every dependency mocked, a fixed clock and
// predictable ids.
type env struct {
	t         *testing.T
	ctx       lib.CustomContext // as user "u1"
	cards     *repository.MockBaseCardRepository
	decks     *repository.MockBaseDeckRepository
	tracks    *repository.MockBaseTrackRepository
	relations *repository.MockBaseRelationRepository
	tags      *repository.MockBaseTagRepository
	assets    *repository.MockBaseMediaAssetRepository
	audio     *repository.MockBaseCardAudioRepository
	files     *repository.MockBaseMediaFileStore
	graph     *repository.MockBaseGraphRepository
	events    *MockBaseEventPublisher
	tx        *fakeTx
	deps      *Deps
}

const now int64 = 1_700_000_000

func newEnv(t *testing.T) *env {
	t.Helper()
	opt := WithT(t)
	e := &env{
		t:         t,
		ctx:       lib.NewCustomContext(context.Background()).WithUserID("u1"),
		cards:     repository.NewMockBaseCardRepository(opt),
		decks:     repository.NewMockBaseDeckRepository(opt),
		tracks:    repository.NewMockBaseTrackRepository(opt),
		relations: repository.NewMockBaseRelationRepository(opt),
		tags:      repository.NewMockBaseTagRepository(opt),
		assets:    repository.NewMockBaseMediaAssetRepository(opt),
		audio:     repository.NewMockBaseCardAudioRepository(opt),
		files:     repository.NewMockBaseMediaFileStore(opt),
		graph:     repository.NewMockBaseGraphRepository(opt),
		events:    NewMockBaseEventPublisher(opt),
		tx:        &fakeTx{},
	}
	ids := 0
	e.deps = &Deps{
		Cards: e.cards, Decks: e.decks, Tracks: e.tracks, Relations: e.relations, Tags: e.tags,
		Assets: e.assets, Audio: e.audio, Files: e.files, Graph: e.graph, Tx: e.tx, Events: e.events,
		Now:   func() time.Time { return time.Unix(now, 0) },
		NewID: func() string { ids++; return fmt.Sprintf("id%d", ids) },
	}
	return e
}

// as returns a context for another user.
func (e *env) as(user string) lib.CustomContext {
	return lib.NewCustomContext(context.Background()).WithUserID(user)
}

// fakeTx runs the callback directly and counts transactions.
type fakeTx struct{ calls int }

func (f *fakeTx) WithTransaction(ctx lib.CustomContext, fn func(lib.CustomContext) lib.CustomError) lib.CustomError {
	f.calls++
	return fn(ctx)
}

func anyCtx() lib.CustomContext { return Any[lib.CustomContext]() }

func ok() lib.CustomError { return lib.CustomError{} }

func notFound() lib.CustomError {
	return lib.CustomError{Code: lib.ErrorCodeNotFound, Error: fmt.Errorf("not found")}
}

func requireOK(t *testing.T, cerr lib.CustomError) {
	t.Helper()
	if cerr.IsNotEmpty() {
		t.Fatalf("unexpected error: %s %v", cerr.Code, cerr.Error)
	}
}

func requireCode(t *testing.T, cerr lib.CustomError, code lib.ErrorCode) {
	t.Helper()
	if cerr.Code != code {
		t.Fatalf("error = %q (%v), want %q", cerr.Code, cerr.Error, code)
	}
}

func requireContains(t *testing.T, cerr lib.CustomError, text string) {
	t.Helper()
	if cerr.Error == nil || !strings.Contains(cerr.Error.Error(), text) {
		t.Fatalf("error %v does not mention %q", cerr.Error, text)
	}
}

// Content builders.

func textCard(id string, version int, status domain.VersionStatus, author string) *domain.CardVersion {
	cv := &domain.CardVersion{CardID: id, Version: version, Status: status, CreatedBy: author,
		MediaItems: []*domain.MediaItem{{ID: "t1", Type: domain.MediaText, Text: &domain.TextContent{Markdown: "idea " + id}}}}
	if status != domain.StatusDraft {
		cv.ContentHash = "sha256:" + id
	}
	return cv
}

func requires(id string, from, to domain.NodeRef, status domain.VersionStatus, by string) *domain.Relation {
	return &domain.Relation{ID: id, From: from, To: to, Type: domain.RelationRequires, Status: status, CreatedBy: by}
}

// stubCard makes card id exist with the given versions (oldest first).
func (e *env) stubCard(id, author string, versions ...*domain.CardVersion) {
	When(e.cards.GetCard(anyCtx(), Eq(id))).ThenReturn(&domain.Card{ID: id, AuthorID: author}, ok())
	When(e.cards.ListCardVersions(anyCtx(), Eq(id))).ThenReturn(versions, ok())
	for _, v := range versions {
		When(e.cards.GetCardVersion(anyCtx(), Eq(id), Eq(v.Version))).ThenReturn(v, ok())
	}
}

// stubDeck makes deck id exist with the given versions (oldest first).
func (e *env) stubDeck(id, author string, versions ...*domain.DeckVersion) {
	When(e.decks.GetDeck(anyCtx(), Eq(id))).ThenReturn(&domain.Deck{ID: id, AuthorID: author}, ok())
	When(e.decks.ListDeckVersions(anyCtx(), Eq(id))).ThenReturn(versions, ok())
	for _, v := range versions {
		When(e.decks.GetDeckVersion(anyCtx(), Eq(id), Eq(v.Version))).ThenReturn(v, ok())
	}
}

// stubTrack makes track id exist with the given versions (oldest first).
func (e *env) stubTrack(id, author string, versions ...*domain.TrackVersion) {
	When(e.tracks.GetTrack(anyCtx(), Eq(id))).ThenReturn(&domain.Track{ID: id, AuthorID: author}, ok())
	When(e.tracks.ListTrackVersions(anyCtx(), Eq(id))).ThenReturn(versions, ok())
	for _, v := range versions {
		When(e.tracks.GetTrackVersion(anyCtx(), Eq(id), Eq(v.Version))).ThenReturn(v, ok())
	}
}

// savedCardVersions returns every card version passed to SaveCardVersion.
func (e *env) savedCardVersions() []*domain.CardVersion {
	_, saved := e.cards.VerifyWasCalled(AtLeast(0)).SaveCardVersion(anyCtx(), Any[*domain.CardVersion]()).GetAllCapturedArguments()
	return saved
}

func (e *env) savedDeckVersions() []*domain.DeckVersion {
	_, saved := e.decks.VerifyWasCalled(AtLeast(0)).SaveDeckVersion(anyCtx(), Any[*domain.DeckVersion]()).GetAllCapturedArguments()
	return saved
}

func (e *env) savedRelations() []*domain.Relation {
	_, saved := e.relations.VerifyWasCalled(AtLeast(0)).Save(anyCtx(), Any[*domain.Relation]()).GetAllCapturedArguments()
	return saved
}

func (e *env) publishedEvents() []interface{} {
	_, events := e.events.VerifyWasCalled(AtLeast(0)).Publish(anyCtx(), Any[interface{}]()).GetAllCapturedArguments()
	return events
}
