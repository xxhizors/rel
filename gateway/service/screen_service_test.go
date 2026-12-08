package service

import (
	"context"
	"fmt"
	"maps"
	"strings"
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
	decks  []*kpb.PublishedDeckSummary
	tracks []*kpb.PublishedTrackSummary
	deck   map[string]*kpb.GetPublishedDeckResponse
	err    error
	signed [][]string // asset ids of each GetMediaURLs call
}

func (f *fakeKnowledge) GetMediaURLs(_ context.Context, in *kpb.GetMediaURLsRequest, _ ...grpc.CallOption) (*kpb.GetMediaURLsResponse, error) {
	f.signed = append(f.signed, in.GetAssetIds())
	urls := map[string]string{}
	for _, id := range in.GetAssetIds() {
		urls[id] = "https://media.example/" + id + "?sig"
	}
	return &kpb.GetMediaURLsResponse{Urls: urls}, f.err
}

func (f *fakeKnowledge) ListPublishedDecks(context.Context, *kpb.ListPublishedDecksRequest, ...grpc.CallOption) (*kpb.ListPublishedDecksResponse, error) {
	return &kpb.ListPublishedDecksResponse{Decks: f.decks}, f.err
}

func (f *fakeKnowledge) ListPublishedTracks(context.Context, *kpb.ListPublishedTracksRequest, ...grpc.CallOption) (*kpb.ListPublishedTracksResponse, error) {
	return &kpb.ListPublishedTracksResponse{Tracks: f.tracks}, f.err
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

// GetPublishedTrack resolves steps from the fake's own lists, as Knowledge does.
func (f *fakeKnowledge) GetPublishedTrack(_ context.Context, in *kpb.GetPublishedTrackRequest, _ ...grpc.CallOption) (*kpb.GetPublishedTrackResponse, error) {
	if f.err != nil {
		return nil, f.err
	}
	for _, t := range f.tracks {
		if t.GetTrack().GetTrackId() != in.GetTrackId() {
			continue
		}
		res := &kpb.GetPublishedTrackResponse{Track: t.GetTrack(), Stats: t.GetStats()}
		for _, st := range t.GetTrack().GetSteps() {
			if st.GetKind() == kpb.TrackStepKind_TRACK_STEP_KIND_TRACK {
				for _, n := range f.tracks {
					if n.GetTrack().GetTrackId() == st.GetId() {
						res.Steps = append(res.Steps, &kpb.PublishedTrackStep{Item: &kpb.PublishedTrackStep_Track{Track: n}})
					}
				}
				continue
			}
			for _, d := range f.decks {
				if d.GetDeckId() == st.GetId() {
					res.Steps = append(res.Steps, &kpb.PublishedTrackStep{Item: &kpb.PublishedTrackStep_Deck{Deck: d}})
				}
			}
		}
		return res, nil
	}
	return nil, status.Error(codes.NotFound, "track "+in.GetTrackId()+" has no published version")
}

func deckStep(id string) *kpb.TrackStep {
	return &kpb.TrackStep{Kind: kpb.TrackStepKind_TRACK_STEP_KIND_DECK, Id: id}
}

func trackStep(id string) *kpb.TrackStep {
	return &kpb.TrackStep{Kind: kpb.TrackStepKind_TRACK_STEP_KIND_TRACK, Id: id}
}

// Path "learn" = intro, then series "Replication" (r1, r2), then outro.
// Deck "loose" is in no track.
func sampleKnowledge() *fakeKnowledge {
	deck := func(id, title string, cards, mins int32) *kpb.PublishedDeckSummary {
		return &kpb.PublishedDeckSummary{DeckId: id, Title: title, Tags: []string{"distributed"}, Stats: &kpb.DeckStats{CardCount: cards, EstimatedMinutes: mins}}
	}
	return &fakeKnowledge{
		decks: []*kpb.PublishedDeckSummary{
			deck("intro", "Why distribute?", 6, 9), deck("r1", "Leaders", 1, 1), deck("r2", "Lag", 2, 2),
			deck("outro", "Putting it together", 3, 4), deck("loose", "Odds and ends", 2, 2),
		},
		tracks: []*kpb.PublishedTrackSummary{
			{Track: &kpb.TrackVersion{TrackId: "series", Title: "Replication", Steps: []*kpb.TrackStep{deckStep("r1"), deckStep("r2")}},
				Stats: &kpb.TrackStats{DeckCount: 2, EstimatedMinutes: 3}},
			{Track: &kpb.TrackVersion{TrackId: "learn", Title: "Learn distributed systems", Steps: []*kpb.TrackStep{deckStep("intro"), trackStep("series"), deckStep("outro")}},
				Stats: &kpb.TrackStats{DeckCount: 4, EstimatedMinutes: 16}},
		},
		deck: map[string]*kpb.GetPublishedDeckResponse{
			"r2": {
				Deck: &kpb.DeckVersion{DeckId: "r2", Version: 3, Title: "Lag", Checks: []*kpb.Check{{Id: "k1", Prompt: "Why replicate?", Answer: "Availability"}}},
				Cards: []*kpb.CardVersion{
					{CardId: "c1", Version: 1, MediaItems: []*kpb.MediaItem{{Id: "t1", Type: kpb.MediaType_MEDIA_TYPE_TEXT}},
						Checks: []*kpb.Check{{Id: "k1", Prompt: "What is a replica?", Answer: "A copy"}}},
					{CardId: "c2", Version: 2, Provenance: &kpb.Provenance{Citations: []*kpb.Citation{{SourceId: "s1"}}}},
				},
				Stats: &kpb.DeckStats{CardCount: 2, EstimatedMinutes: 4},
			},
			"spoken": {
				Deck:  &kpb.DeckVersion{DeckId: "spoken", Version: 1, Title: "Spoken"},
				Cards: []*kpb.CardVersion{{CardId: "c1", Version: 2}, {CardId: "c2", Version: 1}},
				Audio: []*kpb.CardAudio{{CardId: "c1", Version: 2, AssetId: "au1", DurationMs: 41000}},
			},
			"outro": {Deck: &kpb.DeckVersion{DeckId: "outro", Version: 1, Title: "Putting it together"}, Stats: &kpb.DeckStats{CardCount: 3, EstimatedMinutes: 4}},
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

func ids(screen *pb.Screen) []string {
	var out []string
	for _, w := range screen.GetWidgets() {
		out = append(out, w.GetId())
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestHomeGroupsByTrack(t *testing.T) {
	screen := get(t, sampleKnowledge(), ScreenHome, nil)
	if got, want := ids(screen), []string{"track:learn", "more"}; !equal(got, want) {
		t.Fatalf("widgets = %v, want %v (no header: the app bar names the app; only top-level tracks get a row; decks in no track go last)", got, want)
	}
	row := screen.GetWidgets()[0].GetShelf()
	if row.GetTitle() != "Learn distributed systems" || len(row.GetItems()) != 3 {
		t.Fatalf("row = %+v", row)
	}
	first := row.GetItems()[0].GetDeck()
	if !equal(first.GetFacts(), []string{"Part 1", "6 cards", "9 min"}) {
		t.Fatalf("facts = %v", first.GetFacts())
	}
	if p := first.GetAction().GetOpenScreen().GetParams(); p[ParamDeckID] != "intro" || p[ParamTrackID] != "learn" {
		t.Fatalf("a deck opened from a track remembers it: %v", p)
	}
	series := row.GetItems()[1].GetTrack()
	if series.GetTitle() != "Replication" || !equal(series.GetFacts(), []string{"Part 2", "2 decks", "3 min"}) {
		t.Fatalf("nested track tile = %+v", series)
	}
	if a := series.GetAction().GetOpenScreen(); a.GetName() != ScreenTrack || a.GetParams()[ParamTrackID] != "series" {
		t.Fatalf("the tile opens the track: %+v", a)
	}
	if row.GetMore() != nil {
		t.Fatalf("a row that already shows every part has no See all: %+v", row.GetMore())
	}
	if p := row.GetTitleAction().GetOpenScreen().GetParams(); p[ParamTrackID] != "learn" {
		t.Fatalf("the row title opens the track's list: %+v", row.GetTitleAction())
	}
	if screen.GetWidgets()[1].GetShelf().GetMore() != nil {
		t.Fatal("the loose decks row has no list to open")
	}
	more := screen.GetWidgets()[1].GetShelf().GetItems()
	if len(more) != 1 || more[0].GetDeck().GetDeckId() != "loose" || more[0].GetDeck().GetFacts()[0] != "2 cards" {
		t.Fatalf("decks in no track, without part numbers: %+v", more)
	}
}

func TestHomeWithoutDecksShowsEmptyState(t *testing.T) {
	screen := get(t, &fakeKnowledge{}, ScreenHome, nil)
	if len(screen.GetWidgets()) != 1 || screen.GetWidgets()[0].GetEmptyState() == nil {
		t.Fatalf("just the empty state, got %v", ids(screen))
	}
}

func TestTrackScreenListsPartsInOrder(t *testing.T) {
	screen := get(t, sampleKnowledge(), ScreenTrack, map[string]string{ParamTrackID: "learn"})
	header := screen.GetWidgets()[0].GetHeader()
	if header.GetTitle() != "Learn distributed systems" || header.GetSubtitle() != "3 parts · 16 min" {
		t.Fatalf("header = %+v", header)
	}
	steps := screen.GetWidgets()[1].GetStepList().GetSteps()
	if len(steps) != 3 || steps[0].GetNumber() != 1 || steps[1].GetTitle() != "Replication" || !steps[1].GetIsTrack() || steps[2].GetIsTrack() {
		t.Fatalf("steps = %+v", steps)
	}
	if p := steps[2].GetAction().GetOpenScreen().GetParams(); p[ParamTrackID] != "learn" {
		t.Fatalf("decks open with the track as context: %v", p)
	}
	missing := get(t, sampleKnowledge(), ScreenTrack, map[string]string{ParamTrackID: "nope"})
	if missing.GetWidgets()[0].GetEmptyState() == nil {
		t.Fatal("an unpublished track gets an empty state")
	}
}

func TestReaderCardsCarryFurtherReading(t *testing.T) {
	k := sampleKnowledge()
	k.deck["r2"].FurtherReading = []*kpb.FurtherReading{{CardId: "c2", DeckId: "intro", DeckTitle: "Why distribute?"}}
	cards := get(t, k, ScreenDeck, map[string]string{ParamDeckID: "r2"}).GetWidgets()[0].GetDeckReader().GetCards()
	if len(cards[0].GetFurtherReading()) != 0 {
		t.Fatal("only the card with a link shows one")
	}
	link := cards[1].GetFurtherReading()
	if len(link) != 1 || link[0].GetLabel() != "Why distribute?" || link[0].GetAction().GetOpenScreen().GetParams()[ParamDeckID] != "intro" {
		t.Fatalf("further reading = %+v", link)
	}
}

func TestDeckScreen(t *testing.T) {
	screen := get(t, sampleKnowledge(), ScreenDeck, map[string]string{ParamDeckID: "r2"})
	reader := screen.GetWidgets()[0].GetDeckReader()
	if reader.GetVersion() != 3 || reader.GetEstimatedMinutes() != 4 || len(reader.GetCards()) != 2 || len(reader.GetCards()[1].GetCitations()) != 1 {
		t.Fatalf("reader = %+v", reader)
	}
	if reader.GetClose().GetOpenScreen().GetName() != ScreenHome || reader.GetFinish().GetOpenScreen().GetParams()[ParamTrackID] != "" {
		t.Fatal("read on its own: close goes home, finish has no track")
	}
	inTrack := get(t, sampleKnowledge(), ScreenDeck, map[string]string{ParamDeckID: "r2", ParamTrackID: "learn"}).GetWidgets()[0].GetDeckReader()
	if c := inTrack.GetClose().GetOpenScreen(); c.GetName() != ScreenTrack || c.GetParams()[ParamTrackID] != "learn" {
		t.Fatalf("read in a track: close returns to the track: %+v", c)
	}
	if inTrack.GetFinish().GetOpenScreen().GetParams()[ParamTrackID] != "learn" {
		t.Fatal("finish carries the track on")
	}
}

func TestDeckScreenCarriesRecordings(t *testing.T) {
	k := sampleKnowledge()
	reader := get(t, k, ScreenDeck, map[string]string{ParamDeckID: "spoken"}).GetWidgets()[0].GetDeckReader()
	c1, c2 := reader.GetCards()[0], reader.GetCards()[1]
	if c1.GetAudioAssetId() != "au1" || c1.GetAudioDurationMs() != 41000 || reader.GetAssetUrls()["au1"] == "" {
		t.Fatalf("recorded card = %+v, urls %v", c1, reader.GetAssetUrls())
	}
	if c2.GetAudioAssetId() != "" {
		t.Fatal("a card without a recording has no audio")
	}
}

func TestDeckFinish(t *testing.T) {
	t.Run("on its own", func(t *testing.T) {
		finish := get(t, sampleKnowledge(), ScreenDeckFinish, map[string]string{ParamDeckID: "r2"}).GetWidgets()[0].GetFinish()
		checks := finish.GetChecks()
		if finish.GetMessage() != "2 cards · 4 min" || len(checks) != 2 || checks[0].GetId() != "c1:k1" || checks[1].GetId() != "deck:k1" {
			t.Fatalf("card checks in reading order, then deck checks: %+v", finish)
		}
		if finish.GetActions()[0].GetLabel() != "Back to home" {
			t.Fatalf("actions = %+v", finish.GetActions())
		}
	})
	t.Run("next deck in the track, across a nested track's end", func(t *testing.T) {
		finish := get(t, sampleKnowledge(), ScreenDeckFinish, map[string]string{ParamDeckID: "r2", ParamTrackID: "learn"}).GetWidgets()[0].GetFinish()
		next := finish.GetActions()[0]
		if next.GetLabel() != "Next: Putting it together" || next.GetAction().GetOpenScreen().GetParams()[ParamDeckID] != "outro" {
			t.Fatalf("next = %+v", next)
		}
		if finish.GetActions()[1].GetLabel() != "Back to Learn distributed systems" {
			t.Fatalf("actions = %+v", finish.GetActions())
		}
	})
	t.Run("last deck of the track", func(t *testing.T) {
		finish := get(t, sampleKnowledge(), ScreenDeckFinish, map[string]string{ParamDeckID: "outro", ParamTrackID: "learn"}).GetWidgets()[0].GetFinish()
		if finish.GetMessage() != "3 cards · 4 min. That was the last part of Learn distributed systems." || finish.GetActions()[0].GetLabel() != "Back to Learn distributed systems" {
			t.Fatalf("finish = %+v", finish)
		}
	})
}

func TestDeckScreensForAMissingDeck(t *testing.T) {
	for _, name := range []string{ScreenDeck, ScreenDeckFinish} {
		screen := get(t, sampleKnowledge(), name, map[string]string{ParamDeckID: "gone"})
		if len(screen.GetWidgets()) != 1 || screen.GetWidgets()[0].GetEmptyState() == nil {
			t.Fatalf("%s: an unpublished deck gets an empty state, got %v", name, ids(screen))
		}
	}
}

func TestCoverTone(t *testing.T) {
	a := coverTone(&kpb.PublishedDeckSummary{DeckId: "a", Tags: []string{"consensus"}})
	b := coverTone(&kpb.PublishedDeckSummary{DeckId: "b", Tags: []string{"consensus", "x"}})
	if a != b || a >= CoverTones {
		t.Fatal("decks sharing a first tag share a tone within the palette")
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
		{"track without track_id", sampleKnowledge(), ScreenTrack, nil, connect.CodeInvalidArgument},
		{"knowledge down", unavailable, ScreenHome, nil, connect.CodeUnavailable},
		{"knowledge down while reading", unavailable, ScreenDeck, map[string]string{ParamDeckID: "r2"}, connect.CodeUnavailable},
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

func TestHomeRowShowsAFixedNumberOfParts(t *testing.T) {
	k := sampleKnowledge()
	var steps []*kpb.TrackStep
	for i := 0; i < HomeRowLimit+2; i++ {
		id := fmt.Sprintf("x%d", i)
		k.decks = append(k.decks, &kpb.PublishedDeckSummary{DeckId: id, Title: id, Stats: &kpb.DeckStats{}})
		steps = append(steps, deckStep(id))
	}
	k.tracks = append(k.tracks, &kpb.PublishedTrackSummary{Track: &kpb.TrackVersion{TrackId: "long", Title: "Long", Steps: steps}, Stats: &kpb.TrackStats{}})
	var row *pb.ShelfWidget
	for _, w := range get(t, k, ScreenHome, nil).GetWidgets() {
		if w.GetId() == "track:long" {
			row = w.GetShelf()
		}
	}
	if len(row.GetItems()) != HomeRowLimit || row.GetMore().GetLabel() != fmt.Sprintf("See all %d parts", HomeRowLimit+2) ||
		row.GetMore().GetAction().GetOpenScreen().GetParams()[ParamTrackID] == "" {
		t.Fatalf("row shows %d items, more = %+v", len(row.GetItems()), row.GetMore())
	}
}

func TestCoverImagesAndCardMedia(t *testing.T) {
	k := sampleKnowledge()
	k.decks[0].CoverAssetId = "cover-intro"
	home := get(t, k, ScreenHome, nil)
	intro := home.GetWidgets()[0].GetShelf().GetItems()[0].GetDeck()
	if intro.GetCover().GetImageUrl() != "https://media.example/cover-intro?sig" {
		t.Fatalf("a deck with a cover shows its image: %+v", intro.GetCover())
	}
	if len(k.signed) != 1 || len(k.signed[0]) != 1 {
		t.Fatalf("one signing call for every cover on the screen: %v", k.signed)
	}
	k2 := sampleKnowledge()
	k2.decks[2].CoverAssetId = "cover-r2" // second part of the series
	series := get(t, k2, ScreenHome, nil).GetWidgets()[0].GetShelf().GetItems()[1].GetTrack()
	if series.GetCover().GetImageUrl() != "https://media.example/cover-r2?sig" {
		t.Fatalf("a track uses its first deck cover: %+v", series.GetCover())
	}
	leaders := home.GetWidgets()[0].GetShelf().GetItems()[2].GetDeck()
	if leaders != nil && leaders.GetCover().GetImageUrl() != "" {
		t.Fatal("decks without a cover keep the generated one")
	}

	k.deck["r2"].Cards[0].MediaItems = append(k.deck["r2"].Cards[0].MediaItems,
		&kpb.MediaItem{Id: "i1", Content: &kpb.MediaItem_Image{Image: &kpb.ImageContent{AssetId: "img"}}},
		&kpb.MediaItem{Id: "v1", Content: &kpb.MediaItem_Video{Video: &kpb.VideoContent{AssetId: "vid", PosterAssetId: "poster"}}})
	reader := get(t, k, ScreenDeck, map[string]string{ParamDeckID: "r2"}).GetWidgets()[0].GetDeckReader()
	for _, id := range []string{"img", "vid", "poster"} {
		if reader.GetAssetUrls()[id] == "" {
			t.Fatalf("asset %s has no URL: %v", id, reader.GetAssetUrls())
		}
	}

	before := len(k.signed)
	get(t, sampleKnowledge(), ScreenDeck, map[string]string{ParamDeckID: "outro"})
	if len(k.signed) != before {
		t.Fatal("no media, no signing call")
	}
}

func TestPinnedTracksComeFirstOnHome(t *testing.T) {
	k := sampleKnowledge()
	k.decks = append(k.decks, &kpb.PublishedDeckSummary{DeckId: "about", Title: "What REL is", Stats: &kpb.DeckStats{}})
	k.tracks = append(k.tracks,
		&kpb.PublishedTrackSummary{Track: &kpb.TrackVersion{TrackId: "intro", Title: "What is REL?", Steps: []*kpb.TrackStep{deckStep("about")}}, Stats: &kpb.TrackStats{}})

	plain, err := NewScreenService(k).GetScreen(context.Background(), Client{Catalogue: 1}, ScreenHome, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(plain); got[0] != "track:learn" || got[1] != "track:intro" {
		t.Fatalf("without pins, publishing order: %v", got)
	}
	pinned, err := NewScreenService(k).WithPinnedTracks([]string{"What is REL?", "Not published"}).
		GetScreen(context.Background(), Client{Catalogue: 1}, ScreenHome, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(pinned); got[0] != "track:intro" || got[1] != "track:learn" {
		t.Fatalf("the pinned track comes first; unknown titles are ignored: %v", got)
	}
}

func TestPickChecksCapsTheFinishScreen(t *testing.T) {
	mk := func(prefix string, n int) []*pb.FinishCheck {
		out := make([]*pb.FinishCheck, n)
		for i := range out {
			out[i] = &pb.FinishCheck{Id: fmt.Sprintf("%s%d", prefix, i+1)}
		}
		return out
	}
	idsOf := func(cs []*pb.FinishCheck) string {
		var out []string
		for _, c := range cs {
			out = append(out, c.GetId())
		}
		return strings.Join(out, ",")
	}
	cases := []struct {
		cards, deck int
		want        string
	}{
		{8, 1, "c3,c7,d1"}, // a deck question, then cards spread across the deck
		{8, 0, "c2,c5,c7"}, // only cards: one from each third
		{2, 1, "c1,c2,d1"}, // few enough: all of them
		{8, 4, "d1,d2,d3"}, // deck questions fill the room
		{0, 0, ""},
	}
	for _, c := range cases {
		if got := idsOf(pickChecks(mk("c", c.cards), mk("d", c.deck), FinishCheckLimit)); got != c.want {
			t.Errorf("%d card and %d deck checks: got %s, want %s", c.cards, c.deck, got, c.want)
		}
	}
}

func TestFurtherReadingLeadsBack(t *testing.T) {
	k := sampleKnowledge()
	k.deck["r2"].FurtherReading = []*kpb.FurtherReading{{CardId: "c2", DeckId: "outro", DeckTitle: "Putting it together"}}

	// From card 2 of r2, read in the track "learn".
	link := get(t, k, ScreenDeck, map[string]string{ParamDeckID: "r2", ParamTrackID: "learn"}).
		GetWidgets()[0].GetDeckReader().GetCards()[1].GetFurtherReading()[0].GetAction().GetOpenScreen().GetParams()
	if link[ParamDeckID] != "outro" || link[ParamFrom] != "r2.2.learn" || link[ParamTrackID] != "" {
		t.Fatalf("further reading opens on its own, with the way back: %v", link)
	}

	reader := get(t, k, ScreenDeck, link).GetWidgets()[0].GetDeckReader()
	back := reader.GetBack()
	want := map[string]string{ParamDeckID: "r2", ParamCard: "2", ParamTrackID: "learn"}
	if back.GetLabel() != "Lag" || !maps.Equal(back.GetAction().GetOpenScreen().GetParams(), want) {
		t.Fatalf("back = %+v", back)
	}
	if !maps.Equal(reader.GetClose().GetOpenScreen().GetParams(), want) {
		t.Fatalf("close goes back too: %+v", reader.GetClose())
	}
	if reader.GetFinish().GetOpenScreen().GetParams()[ParamFrom] != "r2.2.learn" {
		t.Fatal("finish keeps the way back")
	}

	finish := get(t, k, ScreenDeckFinish, link).GetWidgets()[0].GetFinish()
	if a := finish.GetActions()[0]; a.GetLabel() != "Back to Lag" || !maps.Equal(a.GetAction().GetOpenScreen().GetParams(), want) {
		t.Fatalf("finish leads back first: %+v", finish.GetActions())
	}

	plain := get(t, k, ScreenDeck, map[string]string{ParamDeckID: "r2"}).GetWidgets()[0].GetDeckReader()
	if plain.GetBack() != nil {
		t.Fatal("no way back for a deck opened directly")
	}
}

func TestTrail(t *testing.T) {
	trail := parseTrail("a.3,b.1.t,bad,c.x,d.0,e.2,f.4")
	if got := formatTrail(trail); got != "b.1.t,e.2,f.4" {
		t.Fatalf("malformed steps skipped, last %d kept: %q", TrailDepth, got)
	}
	// Going back one step keeps the rest of the trail.
	if p := returnTo(trail).GetOpenScreen().GetParams(); p[ParamDeckID] != "f" || p[ParamCard] != "4" || p[ParamFrom] != "b.1.t,e.2" {
		t.Fatalf("return = %v", p)
	}
	if len(parseTrail("")) != 0 {
		t.Fatal("empty param, empty trail")
	}
}

func TestHeadline(t *testing.T) {
	text := func(md string) *kpb.MediaItem {
		return &kpb.MediaItem{Content: &kpb.MediaItem_Text{Text: &kpb.TextContent{Markdown: md}}}
	}
	cases := map[string]*kpb.CardVersion{
		"Gold edges up": {MediaItems: []*kpb.MediaItem{{Id: "img"}, text("\n## Gold edges up\n"), text("**8 December.** ...")}},
		"":              {MediaItems: []*kpb.MediaItem{text("Plain text first")}},
		"Small heading": {MediaItems: []*kpb.MediaItem{text("### Small heading")}},
	}
	for want, c := range cases {
		if got := headline(c); got != want {
			t.Errorf("headline = %q, want %q", got, want)
		}
	}
}

func TestFurtherReadingPreviews(t *testing.T) {
	k := sampleKnowledge()
	k.deck["r2"].FurtherReading = []*kpb.FurtherReading{
		{CardId: "c2", DeckId: "outro", DeckTitle: "Putting it together"},
		{CardId: "c2", DeckId: "gone", DeckTitle: "Unpublished"},
	}
	md := func(s string) *kpb.MediaItem {
		return &kpb.MediaItem{Content: &kpb.MediaItem_Text{Text: &kpb.TextContent{Markdown: s}}}
	}
	k.deck["outro"].Cards = []*kpb.CardVersion{
		{CardId: "o1", MediaItems: []*kpb.MediaItem{md("## One")}}, {CardId: "o2", MediaItems: []*kpb.MediaItem{md("no heading")}},
		{CardId: "o3", MediaItems: []*kpb.MediaItem{md("## Three")}}, {CardId: "o4", MediaItems: []*kpb.MediaItem{md("## Four")}},
		{CardId: "o5", MediaItems: []*kpb.MediaItem{md("## Five")}}, {CardId: "o6", MediaItems: []*kpb.MediaItem{md("## Six")}},
	}
	cards := get(t, k, ScreenDeck, map[string]string{ParamDeckID: "r2", ParamTrackID: "learn"}).GetWidgets()[0].GetDeckReader().GetCards()
	if len(cards[0].GetFurtherDecks()) != 0 {
		t.Fatal("only the linking card has previews")
	}
	previews := cards[1].GetFurtherDecks()
	if len(previews) != 2 {
		t.Fatalf("one preview per link, in order: %+v", previews)
	}
	p := previews[0]
	if p.GetDeck().GetTitle() != "Putting it together" || !equal(p.GetDeck().GetFacts(), []string{"3 cards", "4 min"}) {
		t.Fatalf("thumbnail = %+v", p.GetDeck())
	}
	if !equal(p.GetHeadlines(), []string{"One", "Three", "Four", "Five"}) {
		t.Fatalf("first %d headlines, cards without one skipped: %v", PreviewHeadlines, p.GetHeadlines())
	}
	if a := p.GetDeck().GetAction().GetOpenScreen().GetParams(); a[ParamFrom] != "r2.2.learn" || a[ParamTrackID] != "" {
		t.Fatalf("opens on its own with the way back: %v", a)
	}
	if g := previews[1]; g.GetDeck().GetTitle() != "Unpublished" || len(g.GetHeadlines()) != 0 {
		t.Fatalf("a deck missing from the catalogue still gets a preview: %+v", g)
	}
}

func TestFinishOffersDecksChosenForLater(t *testing.T) {
	finish := get(t, sampleKnowledge(), ScreenDeckFinish, map[string]string{ParamDeckID: "r2", ParamLater: "gone,outro,intro"}).GetWidgets()[0].GetFinish()
	next := finish.GetActions()[0]
	p := next.GetAction().GetOpenScreen().GetParams()
	if next.GetLabel() != "Up next: Putting it together" || p[ParamDeckID] != "outro" || p[ParamLater] != "intro" {
		t.Fatalf("up next = %+v", next)
	}
	if finish.GetActions()[1].GetLabel() != "Back to home" {
		t.Fatalf("the usual actions follow: %+v", finish.GetActions())
	}
}
