package service

import (
	"context"
	"strings"

	"go.uber.org/zap"

	"rel/pkg/log"

	pb "rel/contracts/gen/go/rel/gateway/v1"
	kpb "rel/contracts/gen/go/rel/knowledge/v1"
)

// PreviewHeadlines is how many of a further-reading deck's card headlines
// its preview shows.
const PreviewHeadlines = 4

// furtherDecks previews each further-reading deck for the card that links to
// it: the deck's thumbnail (opening it with the way back, here) and its first
// headlines. A deck whose cards cannot be read still gets its thumbnail.
func (s *ScreenService) furtherDecks(ctx context.Context, links []*kpb.FurtherReading, here func(cardID string) []trailStep) (map[string][]*pb.FurtherDeck, error) {
	out := map[string][]*pb.FurtherDeck{}
	if len(links) == 0 {
		return out, nil
	}
	cat, err := s.catalogue(ctx)
	if err != nil {
		return nil, err
	}
	r := s.reading(ctx, cat)
	headlines := map[string][]string{}
	for _, f := range links {
		id := f.GetDeckId()
		if _, done := headlines[id]; done {
			continue
		}
		headlines[id] = nil
		res, err := s.knowledge.GetPublishedDeck(ctx, &kpb.GetPublishedDeckRequest{DeckId: id})
		if err != nil {
			log.WarnWithContext(ctx, "gateway: further reading preview unavailable", zap.String("deck", id), zap.Error(err))
			continue
		}
		for _, c := range res.GetCards() {
			if h := headline(c); h != "" {
				headlines[id] = append(headlines[id], h)
				if len(headlines[id]) == PreviewHeadlines {
					break
				}
			}
		}
	}
	for _, f := range links {
		open := openScreen(ScreenDeck, withTrail(map[string]string{ParamDeckID: f.GetDeckId()}, here(f.GetCardId())))
		thumb := &pb.DeckThumbnail{DeckId: f.GetDeckId(), Title: f.GetDeckTitle(), Cover: &pb.Cover{Tone: tone(f.GetDeckId())}}
		if d, ok := cat.decks[f.GetDeckId()]; ok {
			thumb = cat.deckThumbnail(d, 0, "", r)
		}
		thumb.Action = open
		out[f.GetCardId()] = append(out[f.GetCardId()], &pb.FurtherDeck{Deck: thumb, Headlines: headlines[f.GetDeckId()]})
	}
	return out, nil
}

// parseLater reads the "later" param: decks the reader chose to read after
// this one, in order. Ids contain no commas.
func parseLater(later string) []string {
	var out []string
	for _, id := range strings.Split(later, ",") {
		if id = strings.TrimSpace(id); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// upNext is the finish screen's first button when the reader chose decks to
// read after this one: the first that is published, carrying the rest on.
func (c *catalogue) upNext(later []string) *pb.Button {
	for i, id := range later {
		d, ok := c.decks[id]
		if !ok {
			continue
		}
		params := map[string]string{ParamDeckID: id}
		if rest := later[i+1:]; len(rest) > 0 {
			params[ParamLater] = strings.Join(rest, ",")
		}
		return &pb.Button{Label: "Up next: " + d.GetTitle(), Action: openScreen(ScreenDeck, params)}
	}
	return nil
}
