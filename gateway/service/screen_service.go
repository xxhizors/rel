// Package service builds the viewer app's screens from Knowledge. Screens are
// defined here in code for now (one builder per screen); later they become
// data edited from the dashboard. See frontend.md.
package service

import (
	"context"
	"fmt"
	"hash/fnv"

	"connectrpc.com/connect"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "rel/contracts/gen/go/rel/gateway/v1"
	kpb "rel/contracts/gen/go/rel/knowledge/v1"
)

// Screen names. App routes map one-to-one to them: / → home,
// /decks/[deckId] → deck, /decks/[deckId]/finish → deck_finish.
const (
	ScreenHome       = "home"
	ScreenDeck       = "deck"
	ScreenDeckFinish = "deck_finish"

	ParamDeckID = "deck_id"
)

// CoverTones is how many generated cover tones the apps' palette has. Apps
// wrap the tone with modulo, so changing this never breaks them.
const CoverTones = 8

// BaseKnowledgeReader is the part of Knowledge the gateway reads. The
// generated KnowledgeServiceClient satisfies it, so the gateway talks to
// Knowledge only through its public contract.
type BaseKnowledgeReader interface {
	ListTags(ctx context.Context, in *kpb.ListTagsRequest, opts ...grpc.CallOption) (*kpb.ListTagsResponse, error)
	ListPublishedDecks(ctx context.Context, in *kpb.ListPublishedDecksRequest, opts ...grpc.CallOption) (*kpb.ListPublishedDecksResponse, error)
	GetPublishedDeck(ctx context.Context, in *kpb.GetPublishedDeckRequest, opts ...grpc.CallOption) (*kpb.GetPublishedDeckResponse, error)
}

// BaseScreenService builds a screen by name. Errors are *connect.Error.
type BaseScreenService interface {
	GetScreen(ctx context.Context, client Client, name string, params map[string]string) (*pb.Screen, error)
}

type ScreenService struct {
	knowledge BaseKnowledgeReader
}

func NewScreenService(knowledge BaseKnowledgeReader) *ScreenService {
	return &ScreenService{knowledge: knowledge}
}

func (s *ScreenService) GetScreen(ctx context.Context, client Client, name string, params map[string]string) (*pb.Screen, error) {
	var (
		screen *pb.Screen
		err    error
	)
	switch name {
	case ScreenHome:
		screen, err = s.home(ctx)
	case ScreenDeck:
		screen, err = s.deck(ctx, params[ParamDeckID])
	case ScreenDeckFinish:
		screen, err = s.deckFinish(ctx, params[ParamDeckID])
	default:
		return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("unknown screen %q", name))
	}
	if err != nil {
		return nil, err
	}
	screen.Widgets = forCatalogue(screen.Widgets, client.Catalogue)
	return screen, nil
}

// home: a header, then one shelf per tag in tag-list order holding the decks
// that carry it, then a shelf of untagged decks. A deck with several tags is
// on several shelves.
func (s *ScreenService) home(ctx context.Context) (*pb.Screen, error) {
	tags, err := s.knowledge.ListTags(ctx, &kpb.ListTagsRequest{})
	if err != nil {
		return nil, fromKnowledge(err)
	}
	decks, err := s.knowledge.ListPublishedDecks(ctx, &kpb.ListPublishedDecksRequest{})
	if err != nil {
		return nil, fromKnowledge(err)
	}

	screen := &pb.Screen{Name: ScreenHome, Title: "REL", Widgets: []*pb.Widget{
		{Id: "header", Kind: &pb.Widget_Header{Header: &pb.HeaderWidget{Title: "REL", Subtitle: "Read, evaluate, learn"}}},
	}}
	if len(decks.GetDecks()) == 0 {
		screen.Widgets = append(screen.Widgets, &pb.Widget{Id: "empty", Kind: &pb.Widget_EmptyState{EmptyState: &pb.EmptyStateWidget{
			Message: "No decks yet. Check back soon.",
		}}})
		return screen, nil
	}

	byTag := map[string][]*pb.DeckThumbnail{}
	var untagged []*pb.DeckThumbnail
	for _, d := range decks.GetDecks() {
		thumb := thumbnail(d)
		if len(d.GetTags()) == 0 {
			untagged = append(untagged, thumb)
		}
		for _, t := range d.GetTags() {
			byTag[t] = append(byTag[t], thumb)
		}
	}
	for _, t := range tags.GetTags() {
		if thumbs := byTag[t.GetSlug()]; len(thumbs) > 0 {
			screen.Widgets = append(screen.Widgets, shelf("shelf:"+t.GetSlug(), t.GetName(), thumbs))
		}
	}
	if len(untagged) > 0 {
		screen.Widgets = append(screen.Widgets, shelf("shelf:untagged", "More decks", untagged))
	}
	return screen, nil
}

// deck: the deck reader. A deck that is not published (or no longer exists)
// gets an empty state, so the app needs no special case.
func (s *ScreenService) deck(ctx context.Context, deckID string) (*pb.Screen, error) {
	res, screen, err := s.publishedDeck(ctx, ScreenDeck, deckID)
	if res == nil {
		return screen, err
	}
	d := res.GetDeck()
	cards := make([]*pb.ReaderCard, len(res.GetCards()))
	for i, c := range res.GetCards() {
		cards[i] = &pb.ReaderCard{
			CardId:     c.GetCardId(),
			Version:    c.GetVersion(),
			MediaItems: c.GetMediaItems(),
			Citations:  c.GetProvenance().GetCitations(),
		}
	}
	return &pb.Screen{Name: ScreenDeck, Title: d.GetTitle(), Widgets: []*pb.Widget{
		{Id: "reader", Kind: &pb.Widget_DeckReader{DeckReader: &pb.DeckReaderWidget{
			DeckId:           d.GetDeckId(),
			Version:          d.GetVersion(),
			Title:            d.GetTitle(),
			Cards:            cards,
			AssetUrls:        map[string]string{}, // media URLs: next step (presigned downloads)
			EstimatedMinutes: res.GetStats().GetEstimatedMinutes(),
			Finish:           openScreen(ScreenDeckFinish, map[string]string{ParamDeckID: d.GetDeckId()}),
			Close:            openScreen(ScreenHome, nil),
		}}},
	}}, nil
}

// deck_finish: what the reader sees after the last card. The finish widget
// carries the title; a header would repeat it.
func (s *ScreenService) deckFinish(ctx context.Context, deckID string) (*pb.Screen, error) {
	res, screen, err := s.publishedDeck(ctx, ScreenDeckFinish, deckID)
	if res == nil {
		return screen, err
	}
	d := res.GetDeck()
	// Each card's recall checks in reading order, then the deck's own
	// synthesis checks. Ids are unique only within their card or deck.
	var checks []*pb.FinishCheck
	for _, card := range res.GetCards() {
		for _, c := range card.GetChecks() {
			checks = append(checks, &pb.FinishCheck{Id: card.GetCardId() + ":" + c.GetId(), Prompt: c.GetPrompt(), Answer: c.GetAnswer()})
		}
	}
	for _, c := range d.GetChecks() {
		checks = append(checks, &pb.FinishCheck{Id: "deck:" + c.GetId(), Prompt: c.GetPrompt(), Answer: c.GetAnswer()})
	}
	again := openScreen(ScreenDeck, map[string]string{ParamDeckID: d.GetDeckId()})
	return &pb.Screen{Name: ScreenDeckFinish, Title: d.GetTitle(), Widgets: []*pb.Widget{
		{Id: "finish", Kind: &pb.Widget_Finish{Finish: &pb.FinishWidget{
			DeckId:  d.GetDeckId(),
			Title:   "You finished " + d.GetTitle(),
			Message: plural(int(res.GetStats().GetCardCount()), "card") + " · " + minutes(res.GetStats().GetEstimatedMinutes()),
			Checks:  checks,
			Actions: []*pb.Button{
				{Label: "Back to home", Action: openScreen(ScreenHome, nil)},
				{Label: "Read again", Action: again},
			},
		}}},
	}}, nil
}

// publishedDeck loads a deck for the deck screens. When there is nothing to
// read it returns a nil response and either the screen to show instead (deck
// not published) or an error.
func (s *ScreenService) publishedDeck(ctx context.Context, name, deckID string) (*kpb.GetPublishedDeckResponse, *pb.Screen, error) {
	if deckID == "" {
		return nil, nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("screen %s needs param %s", name, ParamDeckID))
	}
	res, err := s.knowledge.GetPublishedDeck(ctx, &kpb.GetPublishedDeckRequest{DeckId: deckID})
	if status.Code(err) == codes.NotFound {
		return nil, &pb.Screen{Name: name, Title: "Deck not found", Widgets: []*pb.Widget{
			{Id: "empty", Kind: &pb.Widget_EmptyState{EmptyState: &pb.EmptyStateWidget{
				Message: "This deck isn't available.",
				Action:  &pb.Button{Label: "Back to home", Action: openScreen(ScreenHome, nil)},
			}}},
		}}, nil
	}
	if err != nil {
		return nil, nil, fromKnowledge(err)
	}
	return res, nil, nil
}

func thumbnail(d *kpb.PublishedDeckSummary) *pb.DeckThumbnail {
	return &pb.DeckThumbnail{
		DeckId: d.GetDeckId(),
		Title:  d.GetTitle(),
		Cover:  &pb.Cover{Tone: coverTone(d)},
		Facts:  []string{plural(int(d.GetStats().GetCardCount()), "card"), minutes(d.GetStats().GetEstimatedMinutes())},
		Tags:   d.GetTags(),
		Action: openScreen(ScreenDeck, map[string]string{ParamDeckID: d.GetDeckId()}),
	}
}

func shelf(id, title string, decks []*pb.DeckThumbnail) *pb.Widget {
	return &pb.Widget{Id: id, Kind: &pb.Widget_Shelf{Shelf: &pb.ShelfWidget{Title: title, Decks: decks}}}
}

func openScreen(name string, params map[string]string) *pb.Action {
	return &pb.Action{Kind: &pb.Action_OpenScreen{OpenScreen: &pb.OpenScreen{Name: name, Params: params}}}
}

// coverTone colours a generated cover by the deck's first tag (decks on one
// subject look related), or by the deck id when it has no tags. Stable, so a
// cover never changes colour between visits.
func coverTone(d *kpb.PublishedDeckSummary) int32 {
	key := d.GetDeckId()
	if len(d.GetTags()) > 0 {
		key = d.GetTags()[0]
	}
	h := fnv.New32a()
	h.Write([]byte(key))
	return int32(h.Sum32() % CoverTones)
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func minutes(n int32) string {
	return fmt.Sprintf("%d min", n)
}

// widgetCatalogue is the catalogue version that introduced each widget kind.
// A widget newer than the client's catalogue is left out.
func widgetCatalogue(w *pb.Widget) int {
	switch w.GetKind().(type) {
	case *pb.Widget_Header, *pb.Widget_Shelf, *pb.Widget_Text, *pb.Widget_DeckReader, *pb.Widget_Finish, *pb.Widget_EmptyState:
		return 1
	default:
		return CurrentCatalogue
	}
}

func forCatalogue(widgets []*pb.Widget, catalogue int) []*pb.Widget {
	out := make([]*pb.Widget, 0, len(widgets))
	for _, w := range widgets {
		if widgetCatalogue(w) <= catalogue {
			out = append(out, w)
		}
	}
	return out
}

// fromKnowledge turns a Knowledge gRPC error into a Connect error. gRPC and
// Connect share code numbers.
func fromKnowledge(err error) error {
	st := status.Convert(err)
	return connect.NewError(connect.Code(st.Code()), fmt.Errorf("knowledge: %s", st.Message()))
}
