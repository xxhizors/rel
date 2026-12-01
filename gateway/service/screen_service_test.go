package service

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "rel/contracts/gen/go/rel/gateway/v1"
	kpb "rel/contracts/gen/go/rel/knowledge/v1"
)

// fakeKnowledge answers like Knowledge's reading RPCs from fixed data.
type fakeKnowledge struct {
	tags  []*kpb.Tag
	decks []*kpb.PublishedDeckSummary
	deck  map[string]*kpb.GetPublishedDeckResponse
	err   error
}

func (f *fakeKnowledge) ListTags(context.Context, *kpb.ListTagsRequest, ...grpc.CallOption) (*kpb.ListTagsResponse, error) {
	return &kpb.ListTagsResponse{Tags: f.tags}, f.err
}

func (f *fakeKnowledge) ListPublishedDecks(context.Context, *kpb.ListPublishedDecksRequest, ...grpc.CallOption) (*kpb.ListPublishedDecksResponse, error) {
	return &kpb.ListPublishedDecksResponse{Decks: f.decks}, f.err
}

func (f *fakeKnowledge) GetPublishedDeck(_ context.Context, in *kpb.GetPublishedDeckRequest, _ ...grpc.CallOption) (*kpb.GetPublishedDeckResponse, error) {
	if f.err != nil {
		return nil, f.err
	}
	if d, ok := f.deck[in.GetDeckId()]; ok {
		return d, nil
	}
	return nil, status.Error(codes.NotFound, "deck "+in.GetDeckId()+" has no published version")
}

func sampleKnowledge() *fakeKnowledge {
	return &fakeKnowledge{
		tags: []*kpb.Tag{{Slug: "replication", Name: "Replication"}, {Slug: "consensus", Name: "Consensus"}, {Slug: "storage", Name: "Storage"}},
		decks: []*kpb.PublishedDeckSummary{
			{DeckId: "d1", Title: "Replication basics", Tags: []string{"consensus", "replication"}, Stats: &kpb.DeckStats{CardCount: 6, EstimatedMinutes: 9}},
			{DeckId: "d2", Title: "Raft", Tags: []string{"consensus"}, Stats: &kpb.DeckStats{CardCount: 1, EstimatedMinutes: 1}},
			{DeckId: "d3", Title: "Odds and ends", Stats: &kpb.DeckStats{CardCount: 2, EstimatedMinutes: 2}},
		},
		deck: map[string]*kpb.GetPublishedDeckResponse{
			"d1": {
				Deck: &kpb.DeckVersion{DeckId: "d1", Version: 3, Title: "Replication basics", Checks: []*kpb.Check{{Id: "k1", Prompt: "Why replicate?", Answer: "Availability"}}},
				Cards: []*kpb.CardVersion{
					{CardId: "c1", Version: 1, MediaItems: []*kpb.MediaItem{{Id: "t1", Type: kpb.MediaType_MEDIA_TYPE_TEXT}},
						Checks: []*kpb.Check{{Id: "k1", Prompt: "What is a replica?", Answer: "A copy"}}},
					{CardId: "c2", Version: 2, Provenance: &kpb.Provenance{Citations: []*kpb.Citation{{SourceId: "s1"}}}},
				},
				Stats: &kpb.DeckStats{CardCount: 2, EstimatedMinutes: 4},
			},
		},
	}
}

func get(t *testing.T, k *fakeKnowledge, name string, params map[string]string) *pb.Screen {
	t.Helper()
	screen, err := NewScreenService(k).GetScreen(context.Background(), Client{Catalogue: 1}, name, params)
	if err != nil {
		t.Fatalf("GetScreen(%s): %v", name, err)
	}
	return screen
}

func TestHomeHasAShelfPerTagInTagOrder(t *testing.T) {
	screen := get(t, sampleKnowledge(), ScreenHome, nil)
	var ids []string
	for _, w := range screen.GetWidgets() {
		ids = append(ids, w.GetId())
	}
	want := []string{"header", "shelf:replication", "shelf:consensus", "shelf:untagged"}
	if len(ids) != len(want) {
		t.Fatalf("widgets = %v, want %v (no shelf for a tag without decks)", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("widgets = %v, want %v", ids, want)
		}
	}
	consensus := screen.GetWidgets()[2].GetShelf()
	if consensus.GetTitle() != "Consensus" || len(consensus.GetDecks()) != 2 {
		t.Fatalf("a deck with several tags is on each of their shelves: %+v", consensus)
	}
}

func TestDeckThumbnail(t *testing.T) {
	screen := get(t, sampleKnowledge(), ScreenHome, nil)
	shelf := screen.GetWidgets()[2].GetShelf()
	d1, d2 := shelf.GetDecks()[0], shelf.GetDecks()[1]
	if f := d1.GetFacts(); len(f) != 2 || f[0] != "6 cards" || f[1] != "9 min" {
		t.Fatalf("facts = %v", f)
	}
	if f := d2.GetFacts(); f[0] != "1 card" {
		t.Fatalf("singular card: %v", f)
	}
	open := d1.GetAction().GetOpenScreen()
	if open.GetName() != ScreenDeck || open.GetParams()[ParamDeckID] != "d1" {
		t.Fatalf("thumbnail opens the deck: %+v", open)
	}
	again := get(t, sampleKnowledge(), ScreenHome, nil).GetWidgets()[1].GetShelf().GetDecks()[0]
	if again.GetCover().GetTone() != d1.GetCover().GetTone() || d1.GetCover().GetTone() >= CoverTones {
		t.Fatal("a deck's cover tone is stable and within the palette")
	}
	if d1.GetCover().GetTone() != coverTone(&kpb.PublishedDeckSummary{DeckId: "other", Tags: []string{"consensus"}}) {
		t.Fatal("decks sharing a first tag share a cover tone")
	}
}

func TestHomeWithoutDecksShowsEmptyState(t *testing.T) {
	k := sampleKnowledge()
	k.decks = nil
	screen := get(t, k, ScreenHome, nil)
	if len(screen.GetWidgets()) != 2 || screen.GetWidgets()[1].GetEmptyState() == nil {
		t.Fatalf("header then empty state, got %v", screen.GetWidgets())
	}
}

func TestDeckScreen(t *testing.T) {
	screen := get(t, sampleKnowledge(), ScreenDeck, map[string]string{ParamDeckID: "d1"})
	reader := screen.GetWidgets()[0].GetDeckReader()
	if screen.GetTitle() != "Replication basics" || reader.GetVersion() != 3 || reader.GetEstimatedMinutes() != 4 {
		t.Fatalf("reader = %+v", reader)
	}
	if len(reader.GetCards()) != 2 || reader.GetCards()[0].GetCardId() != "c1" || len(reader.GetCards()[0].GetMediaItems()) != 1 {
		t.Fatalf("cards in reading order with their media items: %+v", reader.GetCards())
	}
	if len(reader.GetCards()[1].GetCitations()) != 1 {
		t.Fatal("citations are shown to readers")
	}
	if f := reader.GetFinish().GetOpenScreen(); f.GetName() != ScreenDeckFinish || f.GetParams()[ParamDeckID] != "d1" {
		t.Fatalf("finish opens deck_finish: %+v", f)
	}
}

func TestDeckFinishScreen(t *testing.T) {
	screen := get(t, sampleKnowledge(), ScreenDeckFinish, map[string]string{ParamDeckID: "d1"})
	if len(screen.GetWidgets()) != 1 {
		t.Fatalf("only the finish widget (it carries the title), got %v", screen.GetWidgets())
	}
	finish := screen.GetWidgets()[0].GetFinish()
	if finish.GetMessage() != "2 cards · 4 min" {
		t.Fatalf("finish = %+v", finish)
	}
	checks := finish.GetChecks()
	if len(checks) != 2 || checks[0].GetId() != "c1:k1" || checks[1].GetId() != "deck:k1" || checks[1].GetAnswer() != "Availability" {
		t.Fatalf("card checks in reading order, then deck checks, with ids unique across both: %+v", checks)
	}
	if len(finish.GetActions()) != 2 || finish.GetActions()[0].GetAction().GetOpenScreen().GetName() != ScreenHome {
		t.Fatalf("actions = %+v", finish.GetActions())
	}
}

func TestDeckScreensForAMissingDeck(t *testing.T) {
	for _, name := range []string{ScreenDeck, ScreenDeckFinish} {
		screen := get(t, sampleKnowledge(), name, map[string]string{ParamDeckID: "gone"})
		if len(screen.GetWidgets()) != 1 || screen.GetWidgets()[0].GetEmptyState() == nil {
			t.Fatalf("%s: an unpublished deck gets an empty state, got %v", name, screen.GetWidgets())
		}
	}
}

func TestGetScreenErrors(t *testing.T) {
	unavailable := sampleKnowledge()
	unavailable.err = status.Error(codes.Unavailable, "down")
	tests := []struct {
		name   string
		k      *fakeKnowledge
		screen string
		params map[string]string
		want   connect.Code
	}{
		{"unknown screen", sampleKnowledge(), "settings", nil, connect.CodeNotFound},
		{"deck without deck_id", sampleKnowledge(), ScreenDeck, nil, connect.CodeInvalidArgument},
		{"knowledge down", unavailable, ScreenHome, nil, connect.CodeUnavailable},
		{"knowledge down while reading", unavailable, ScreenDeck, map[string]string{ParamDeckID: "d1"}, connect.CodeUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewScreenService(tt.k).GetScreen(context.Background(), Client{Catalogue: 1}, tt.screen, tt.params)
			if connect.CodeOf(err) != tt.want {
				t.Fatalf("code = %v, want %v (err %v)", connect.CodeOf(err), tt.want, err)
			}
		})
	}
}

func TestParseClient(t *testing.T) {
	tests := []struct {
		header string
		want   Client
	}{
		{"", Client{Catalogue: 1}},
		{"catalogue=3; app=web@0.1.0", Client{Catalogue: 3, App: "web@0.1.0"}},
		{" app = ios@2.0 ;catalogue= 2 ", Client{Catalogue: 2, App: "ios@2.0"}},
		{"catalogue=abc", Client{Catalogue: 1}},
		{"catalogue=0", Client{Catalogue: 1}},
		{"garbage", Client{Catalogue: 1}},
	}
	for _, tt := range tests {
		if got := ParseClient(tt.header); got != tt.want {
			t.Errorf("ParseClient(%q) = %+v, want %+v", tt.header, got, tt.want)
		}
	}
}
