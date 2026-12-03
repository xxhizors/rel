package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	kpb "rel/contracts/gen/go/rel/knowledge/v1"
	"rel/research/domain"
)

// fakeKnowledge records calls and hands out sequential ids.
type fakeKnowledge struct {
	calls     []string
	n         int
	cards     map[string]*kpb.UpdateCardDraftRequest
	decks     map[string]*kpb.UpdateDeckDraftRequest
	relations []*kpb.AddRelationRequest
	tracks    map[string]*kpb.UpdateTrackDraftRequest
	failOn    string
}

func newFake() *fakeKnowledge {
	return &fakeKnowledge{cards: map[string]*kpb.UpdateCardDraftRequest{}, decks: map[string]*kpb.UpdateDeckDraftRequest{}, tracks: map[string]*kpb.UpdateTrackDraftRequest{}}
}

func (f *fakeKnowledge) id(prefix string) string { f.n++; return fmt.Sprintf("%s%d", prefix, f.n) }

func (f *fakeKnowledge) call(name string) error {
	f.calls = append(f.calls, name)
	if name == f.failOn {
		return status.Error(codes.Unavailable, "down")
	}
	return nil
}

func (f *fakeKnowledge) CreateTag(_ context.Context, in *kpb.CreateTagRequest, _ ...grpc.CallOption) (*kpb.CreateTagResponse, error) {
	f.calls = append(f.calls, "CreateTag")
	return nil, status.Error(codes.AlreadyExists, "tag exists") // existing tags are fine
}
func (f *fakeKnowledge) CreateCardDraft(context.Context, *kpb.CreateCardDraftRequest, ...grpc.CallOption) (*kpb.CreateCardDraftResponse, error) {
	if err := f.call("CreateCardDraft"); err != nil {
		return nil, err
	}
	return &kpb.CreateCardDraftResponse{Card: &kpb.Card{Id: f.id("c")}, Version: &kpb.CardVersion{Version: 1}}, nil
}
func (f *fakeKnowledge) UpdateCardDraft(_ context.Context, in *kpb.UpdateCardDraftRequest, _ ...grpc.CallOption) (*kpb.UpdateCardDraftResponse, error) {
	f.cards[in.GetCardId()] = in
	version := int32(1)
	if strings.HasPrefix(in.GetCardId(), "existing-") {
		version = 4 // a published card gets a new draft version
	}
	return &kpb.UpdateCardDraftResponse{Version: &kpb.CardVersion{Version: version}}, f.call("UpdateCardDraft")
}
func (f *fakeKnowledge) GetDeck(_ context.Context, in *kpb.GetDeckRequest, _ ...grpc.CallOption) (*kpb.GetDeckResponse, error) {
	return &kpb.GetDeckResponse{Versions: []*kpb.DeckVersion{{Version: 1}, {Version: 2, CoverAssetId: "cover-1"}}}, f.call("GetDeck")
}
func (f *fakeKnowledge) GetCard(_ context.Context, in *kpb.GetCardRequest, _ ...grpc.CallOption) (*kpb.GetCardResponse, error) {
	return &kpb.GetCardResponse{Versions: []*kpb.CardVersion{{Version: 1}, {Version: 3}}}, f.call("GetCard")
}
func (f *fakeKnowledge) CreateDeckDraft(context.Context, *kpb.CreateDeckDraftRequest, ...grpc.CallOption) (*kpb.CreateDeckDraftResponse, error) {
	if err := f.call("CreateDeckDraft"); err != nil {
		return nil, err
	}
	return &kpb.CreateDeckDraftResponse{Deck: &kpb.Deck{Id: f.id("d")}}, nil
}
func (f *fakeKnowledge) UpdateDeckDraft(_ context.Context, in *kpb.UpdateDeckDraftRequest, _ ...grpc.CallOption) (*kpb.UpdateDeckDraftResponse, error) {
	f.decks[in.GetDeckId()] = in
	return &kpb.UpdateDeckDraftResponse{}, f.call("UpdateDeckDraft")
}
func (f *fakeKnowledge) AddRelation(_ context.Context, in *kpb.AddRelationRequest, _ ...grpc.CallOption) (*kpb.AddRelationResponse, error) {
	if err := f.call("AddRelation"); err != nil {
		return nil, err
	}
	f.relations = append(f.relations, in)
	return &kpb.AddRelationResponse{Relation: &kpb.Relation{Id: f.id("r")}}, nil
}
func (f *fakeKnowledge) CreateTrackDraft(context.Context, *kpb.CreateTrackDraftRequest, ...grpc.CallOption) (*kpb.CreateTrackDraftResponse, error) {
	return &kpb.CreateTrackDraftResponse{Track: &kpb.Track{Id: f.id("t")}}, f.call("CreateTrackDraft")
}
func (f *fakeKnowledge) UpdateTrackDraft(_ context.Context, in *kpb.UpdateTrackDraftRequest, _ ...grpc.CallOption) (*kpb.UpdateTrackDraftResponse, error) {
	f.tracks[in.GetTrackId()] = in
	return &kpb.UpdateTrackDraftResponse{}, f.call("UpdateTrackDraft")
}

func proposal() *domain.Proposal {
	p := &domain.Proposal{
		ID: "p1", SpecVersion: "0.1", Model: "model-x",
		Sources: []*domain.Source{{ID: "docs", Kind: domain.SourceURL, Title: "React docs", URI: "https://react.dev/learn"}},
		Tags:    []*domain.ProposedTag{{Slug: "react", Name: "React", Status: domain.ItemPending}},
		Cards: []*domain.ProposedCard{
			{Key: "a", Tags: []string{"react"}, Items: []*domain.ProposedMedia{{Text: "## A"}}, Citations: []*domain.Citation{{SourceID: "docs", Locator: "Props", URL: "https://react.dev/learn/passing-props-to-a-component"}},
				Checks: []*domain.Check{{ID: "k1", Prompt: "What are props?", Answer: "Inputs."}}, Spoken: "  Props are a component's inputs.\n"},
			{Key: "b", Items: []*domain.ProposedMedia{{Text: "## B"}, {Diagram: &domain.ProposedDiagram{Syntax: "mermaid", Source: "graph LR; A-->B", Alt: "A to B"}}}, Citations: []*domain.Citation{{SourceID: "docs", Locator: "State"}}},
		},
		Decks: []*domain.ProposedDeck{
			{Key: "d1", Title: "One", Cards: []string{"a"}},
			{Key: "d2", Title: "Two", Cards: []string{"a", "b"}, Checks: []*domain.Check{{ID: "k1", Prompt: "Q?", Answer: "A."}}},
		},
		Relations: []*domain.ProposedRelation{
			{Key: "r1", Type: "requires", From: domain.NodeRef{Kind: domain.NodeCard, Key: "b"}, To: domain.NodeRef{Kind: domain.NodeCard, Key: "a"}},
			{Key: "r2", Type: "requires", From: domain.NodeRef{Kind: domain.NodeDeck, Key: "d2"}, To: domain.NodeRef{Kind: domain.NodeDeck, Key: "d1"}},
		},
		Tracks: []*domain.ProposedTrack{
			{Key: "t1", Title: "Path", Steps: []*domain.ProposedStep{{Deck: "d1"}, {Track: "series"}}},
			{Key: "series", Title: "Series", Steps: []*domain.ProposedStep{{Deck: "d2"}}},
		},
	}
	for _, c := range p.Cards {
		c.Status = domain.ItemAccepted
	}
	for _, d := range p.Decks {
		d.Status = domain.ItemAccepted
	}
	for _, r := range p.Relations {
		r.Status = domain.ItemAccepted
	}
	p.Tracks[0].Status = domain.ItemAccepted
	p.Tracks[1].Status = domain.ItemAccepted
	p.Tags[0].Status = domain.ItemAccepted
	return p
}

func TestApplyCreatesDraftsInDependencyOrder(t *testing.T) {
	f := newFake()
	in := proposal()
	got, err := NewApplyService(f).Apply(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(f.calls, ",") != "CreateTag,CreateCardDraft,UpdateCardDraft,CreateCardDraft,UpdateCardDraft,"+
		"CreateDeckDraft,UpdateDeckDraft,CreateDeckDraft,UpdateDeckDraft,AddRelation,AddRelation,CreateTrackDraft,UpdateTrackDraft,CreateTrackDraft,UpdateTrackDraft" {
		t.Fatalf("calls = %v", f.calls)
	}
	if got.Cards[0].KnowledgeID != "c1" || got.Decks[1].KnowledgeID != "d4" || got.Relations[1].KnowledgeID != "r6" || got.Tracks[1].KnowledgeID != "t7" || got.Tracks[0].KnowledgeID != "t8" {
		t.Fatalf("knowledge ids not recorded: %+v %+v %+v %+v", got.Cards[0], got.Decks[1], got.Relations[1], got.Tracks[0])
	}
	if in.Cards[0].KnowledgeID != "" {
		t.Fatal("Apply must not modify its input")
	}

	card := f.cards["c1"]
	cit := card.GetProvenance().GetCitations()[0]
	if cit.GetSourceTitle() != "React docs" || cit.GetSourceUrl() != "https://react.dev/learn/passing-props-to-a-component" || cit.GetLocator() != "Props" {
		t.Fatalf("citation = %v", cit)
	}
	if card.GetChecks()[0].GetPrompt() != "What are props?" {
		t.Fatalf("card checks = %v", card.GetChecks())
	}
	if card.GetNarration() != "Props are a component's inputs." {
		t.Fatalf("narration = %q, want the spoken script, trimmed", card.GetNarration())
	}
	if gen := card.GetProvenance().GetGeneration(); !gen.GetAuto() || gen.GetMetadata()["model"] != "model-x" || gen.GetMetadata()["proposal"] != "p1" {
		t.Fatalf("generation = %v", gen)
	}
	if f.cards["c2"].GetMediaItems()[1].GetDiagram().GetSyntax() != kpb.DiagramSyntax_DIAGRAM_SYNTAX_MERMAID {
		t.Fatal("diagram mapped")
	}
	if url := f.cards["c2"].GetProvenance().GetCitations()[0].GetSourceUrl(); url != "https://react.dev/learn" {
		t.Fatalf("a citation without its own url uses the source's: %q", url)
	}

	deck := f.decks["d4"]
	if len(deck.GetCards()) != 2 || deck.GetCards()[0].GetCardId() != "c1" || deck.GetCards()[1].GetCardId() != "c2" {
		t.Fatalf("deck reuses card a and pins b: %v", deck.GetCards())
	}
	if deck.GetChecks()[0].GetAnswer() != "A." || !deck.GetGeneration().GetAuto() {
		t.Fatalf("deck = %v", deck)
	}
	path := f.tracks["t8"].GetSteps()
	if len(path) != 2 || path[0].GetId() != "d3" || path[1].GetId() != "t7" || path[1].GetKind() != kpb.TrackStepKind_TRACK_STEP_KIND_TRACK {
		t.Fatalf("the path holds deck d1 then the nested series, created first: %v", path)
	}
	if r := f.relations[1]; r.GetFrom().GetId() != "d4" || r.GetTo().GetId() != "d3" || r.GetFrom().GetKind() != kpb.NodeKind_NODE_KIND_DECK {
		t.Fatalf("deck relation = %v", r)
	}
	if steps := f.tracks["t7"].GetSteps(); len(steps) != 1 || steps[0].GetId() != "d4" {
		t.Fatalf("series steps = %v", steps)
	}
}

func TestApplySkipsWhatIsDiscardedOrAlreadyApplied(t *testing.T) {
	f := newFake()
	p := proposal()
	p.Cards[0].KnowledgeID = "existing-a" // applied by an earlier run
	p.Tracks[0].Status = domain.ItemDiscarded
	p.Tracks[1].Status = domain.ItemDiscarded
	got, err := NewApplyService(f).Apply(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(strings.Join(f.calls, ","), "CreateCardDraft") != 1 || strings.Contains(strings.Join(f.calls, ","), "Track") {
		t.Fatalf("calls = %v", f.calls)
	}
	if ref := f.decks[got.Decks[0].KnowledgeID].GetCards()[0]; ref.GetCardId() != "existing-a" || ref.GetVersion() != 3 {
		t.Fatalf("an applied card is pinned at its latest version: %v", ref)
	}
}

func TestApplyStopsOnErrorAndKeepsProgress(t *testing.T) {
	f := newFake()
	f.failOn = "CreateDeckDraft"
	got, err := NewApplyService(f).Apply(context.Background(), proposal())
	if err == nil || !strings.Contains(err.Error(), "deck d1") {
		t.Fatalf("err = %v", err)
	}
	if got.Cards[0].KnowledgeID == "" || got.Cards[1].KnowledgeID == "" || got.Decks[0].KnowledgeID != "" {
		t.Fatal("cards applied before the failure are recorded, so a retry continues")
	}
}

func TestApplyRefusesProposalsNotReady(t *testing.T) {
	p := proposal()
	p.Cards[1].Status = domain.ItemDiscarded // deck d2 still uses it
	if _, err := NewApplyService(newFake()).Apply(context.Background(), p); err == nil {
		t.Fatal("want refusal")
	}
}

func TestApplyReversionsAnEditedTrack(t *testing.T) {
	f := newFake()
	p := proposal()
	for _, c := range p.Cards {
		c.KnowledgeID = "c-" + c.Key
	}
	for _, d := range p.Decks {
		d.KnowledgeID = "d-" + d.Key
	}
	for _, r := range p.Relations {
		r.KnowledgeID = "r-" + r.Key
	}
	p.Tracks[0].KnowledgeID, p.Tracks[0].Status = "t-path", domain.ItemEdited // already published, now restructured
	got, err := NewApplyService(f).Apply(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Tracks[0].KnowledgeID != "t-path" || f.tracks["t-path"] == nil {
		t.Fatalf("an edited track keeps its id and gets a new draft: %v", f.calls)
	}
	if steps := f.tracks["t-path"].GetSteps(); steps[1].GetId() != got.Tracks[1].KnowledgeID {
		t.Fatalf("its new steps point at the newly created series: %v", steps)
	}
	if strings.Count(strings.Join(f.calls, ","), "CreateTrackDraft") != 1 {
		t.Fatalf("only the new series is created: %v", f.calls)
	}
}

func TestApplyEditsPublishedCardsAndDecks(t *testing.T) {
	f := newFake()
	p := proposal()
	for _, c := range p.Cards {
		c.KnowledgeID = "existing-" + c.Key
	}
	p.Cards[0].Status = domain.ItemEdited // card a is rewritten
	for _, d := range p.Decks {
		d.KnowledgeID = "existing-" + d.Key
	}
	p.Decks[0].Status = domain.ItemEdited // deck d1 re-pins card a's new version
	for _, r := range p.Relations {
		r.KnowledgeID = "existing-" + r.Key
	}
	for _, tr := range p.Tracks {
		tr.KnowledgeID = "existing-" + tr.Key
	}
	p.Relations = append(p.Relations, &domain.ProposedRelation{Key: "more", Status: domain.ItemAccepted, Type: "see_also",
		From: domain.NodeRef{Kind: domain.NodeCard, Key: "a"}, To: domain.NodeRef{Kind: domain.NodeDeck, ExistingID: "other-deck"}})

	got, err := NewApplyService(f).Apply(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	calls := strings.Join(f.calls, ",")
	if strings.Contains(calls, "CreateCardDraft") || strings.Contains(calls, "CreateDeckDraft") {
		t.Fatalf("edits create no new cards or decks: %v", f.calls)
	}
	if f.cards["existing-a"] == nil || f.cards["existing-b"] != nil {
		t.Fatalf("only the edited card gets a new version: %v", f.calls)
	}
	deck := f.decks["existing-d1"]
	if deck.GetCards()[0].GetVersion() != 4 || deck.GetCoverAssetId() != "cover-1" {
		t.Fatalf("the edited deck pins the card's new version and keeps its cover: %v", deck)
	}
	r := f.relations[len(f.relations)-1]
	if r.GetType() != kpb.RelationType_RELATION_TYPE_SEE_ALSO || r.GetFrom().GetId() != "existing-a" || r.GetTo().GetId() != "other-deck" {
		t.Fatalf("see_also relation = %v", r)
	}
	if got.Relations[len(got.Relations)-1].KnowledgeID == "" {
		t.Fatal("the new relation records its Knowledge id")
	}
}

func TestApplyTranslatesEveryMediaKindInOrder(t *testing.T) {
	f := newFake()
	in := proposal()
	in.Cards[0].Items = []*domain.ProposedMedia{
		{Text: "## A"},
		{Image: &domain.ProposedImage{ProposedAsset: domain.ProposedAsset{File: "a.png", AssetID: "img1"}, Alt: "A portrait", Caption: "Riemann", Credit: "Wikimedia Commons, public domain"}},
		{Video: &domain.ProposedVideo{ProposedAsset: domain.ProposedAsset{AssetID: "vid1"}, Transcript: "Hello", Poster: &domain.ProposedAsset{AssetID: "img2"}, Credit: "REL"}},
		{Text: "Body"},
	}
	if _, err := NewApplyService(f).Apply(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	items := f.cards["c1"].GetMediaItems()
	if len(items) != 4 || items[0].GetText().GetMarkdown() != "## A" || items[3].GetText().GetMarkdown() != "Body" {
		t.Fatalf("items keep their order: %v", items)
	}
	img := items[1].GetImage()
	if items[1].GetType() != kpb.MediaType_MEDIA_TYPE_IMAGE || img.GetAssetId() != "img1" || img.GetAlt() != "A portrait" || img.GetCredit() != "Wikimedia Commons, public domain" {
		t.Fatalf("image = %v", items[1])
	}
	if v := items[2].GetVideo(); items[2].GetType() != kpb.MediaType_MEDIA_TYPE_VIDEO || v.GetPosterAssetId() != "img2" || v.GetCredit() != "REL" {
		t.Fatalf("video = %v", items[2])
	}
}

func TestApplyStopsBeforeDraftingWhenAFileIsNotUploaded(t *testing.T) {
	f := newFake()
	in := proposal()
	in.Cards[0].Items = append(in.Cards[0].Items, &domain.ProposedMedia{Image: &domain.ProposedImage{ProposedAsset: domain.ProposedAsset{File: "a.png"}, Alt: "A", Credit: "REL"}})
	_, err := NewApplyService(f).Apply(context.Background(), in)
	if !errors.Is(err, ErrAssetNotUploaded) || !strings.Contains(err.Error(), "a.png") {
		t.Fatalf("err = %v", err)
	}
	for _, c := range f.calls {
		if c == "CreateCardDraft" {
			t.Fatalf("no draft is created for the card: %v", f.calls)
		}
	}
}
