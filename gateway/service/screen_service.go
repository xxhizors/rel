// Package service builds the viewer app's screens from Knowledge. Screens are
// defined here in code for now (one builder per screen); later they become
// data edited from the dashboard. See frontend.md.
package service

import (
	"context"
	"fmt"
	"hash/fnv"
	"slices"

	"connectrpc.com/connect"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "rel/contracts/gen/go/rel/gateway/v1"
	kpb "rel/contracts/gen/go/rel/knowledge/v1"
)

// Screen names. App routes map one-to-one to them: / → home,
// /tracks/[trackId] → track, /decks/[deckId] → deck,
// /decks/[deckId]/finish → deck_finish.
const (
	ScreenHome       = "home"
	ScreenTrack      = "track"
	ScreenDeck       = "deck"
	ScreenDeckFinish = "deck_finish"

	ParamDeckID = "deck_id"
	// ParamTrackID is the track a deck is read as part of: it decides where
	// "close" goes and what "Next" is on the finish screen.
	ParamTrackID = "track_id"
	// ParamFrom is the way back for a deck opened from another deck's
	// further reading (see trail.go).
	ParamFrom = "from"
	// ParamCard opens the deck reader at a card, numbered from 1. Only the
	// way back sets it; the app keeps the reader's own position.
	ParamCard = "card"
	// ParamLater lists decks the reader chose, from further reading, to read
	// after this one; the finish screen offers the first (see further.go).
	ParamLater = "later"
)

// FinishCheckLimit is how many questions the finish screen asks at most:
// enough to recall the deck, few enough to stay optional.
const FinishCheckLimit = 3

// pickChecks chooses at most limit questions for the finish screen. The
// deck's synthesis checks come first (they connect the whole deck); the rest
// of the room goes to card checks spread evenly across the deck. They are
// shown as card checks in reading order, then deck checks.
func pickChecks(cardChecks, deckChecks []*pb.FinishCheck, limit int) []*pb.FinishCheck {
	deck := deckChecks[:min(len(deckChecks), limit)]
	room := limit - len(deck)
	cards := cardChecks
	if len(cards) > room {
		cards = make([]*pb.FinishCheck, room)
		for i := range room {
			// The middle of each of room equal slices of the deck.
			cards[i] = cardChecks[(2*i+1)*len(cardChecks)/(2*room)]
		}
	}
	return append(slices.Clone(cards), deck...)
}

// HomeRowLimit is how many parts of a track a home row shows; a track with
// more gets a "See all" tile.
const HomeRowLimit = 4

// CoverTones is how many generated cover tones the apps' palette has. Apps
// wrap the tone with modulo, so changing this never breaks them.
const CoverTones = 8

// BaseKnowledgeReader is the part of Knowledge the gateway reads. The
// generated KnowledgeServiceClient satisfies it, so the gateway talks to
// Knowledge only through its public contract.
type BaseKnowledgeReader interface {
	ListPublishedDecks(ctx context.Context, in *kpb.ListPublishedDecksRequest, opts ...grpc.CallOption) (*kpb.ListPublishedDecksResponse, error)
	GetPublishedDeck(ctx context.Context, in *kpb.GetPublishedDeckRequest, opts ...grpc.CallOption) (*kpb.GetPublishedDeckResponse, error)
	ListPublishedTracks(ctx context.Context, in *kpb.ListPublishedTracksRequest, opts ...grpc.CallOption) (*kpb.ListPublishedTracksResponse, error)
	GetPublishedTrack(ctx context.Context, in *kpb.GetPublishedTrackRequest, opts ...grpc.CallOption) (*kpb.GetPublishedTrackResponse, error)
	GetMediaURLs(ctx context.Context, in *kpb.GetMediaURLsRequest, opts ...grpc.CallOption) (*kpb.GetMediaURLsResponse, error)
}

// BaseScreenService builds a screen by name. Errors are *connect.Error.
type BaseScreenService interface {
	GetScreen(ctx context.Context, client Client, name string, params map[string]string) (*pb.Screen, error)
}

type ScreenService struct {
	knowledge BaseKnowledgeReader
	// learning, when set, marks what the reader has read (see reading.go).
	learning BaseLearning
	// pinned are track titles shown first on home, in this order.
	pinned []string
}

func NewScreenService(knowledge BaseKnowledgeReader) *ScreenService {
	return &ScreenService{knowledge: knowledge}
}

// WithLearning returns a copy that shows the reader's read and unread decks
// and tracks, and resumes decks where they left off.
func (s *ScreenService) WithLearning(learning BaseLearning) *ScreenService {
	c := *s
	c.learning = learning
	return &c
}

// WithPinnedTracks returns a copy that shows the tracks with these titles
// first on home, in the given order; other tracks follow in publishing order.
// Titles, unlike ids, are the same in every environment. (Later, home layouts
// become data edited from the dashboard.)
func (s *ScreenService) WithPinnedTracks(titles []string) *ScreenService {
	c := *s
	c.pinned = titles
	return &c
}

func (s *ScreenService) GetScreen(ctx context.Context, client Client, name string, params map[string]string) (*pb.Screen, error) {
	var (
		screen *pb.Screen
		err    error
	)
	switch name {
	case ScreenHome:
		screen, err = s.home(ctx)
	case ScreenTrack:
		screen, err = s.track(ctx, params[ParamTrackID])
	case ScreenDeck:
		screen, err = s.deck(ctx, params[ParamDeckID], params[ParamTrackID], parseTrail(params[ParamFrom]))
	case ScreenDeckFinish:
		screen, err = s.deckFinish(ctx, params[ParamDeckID], params[ParamTrackID], parseTrail(params[ParamFrom]), parseLater(params[ParamLater]))
	default:
		return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("unknown screen %q", name))
	}
	if err != nil {
		return nil, err
	}
	screen.Widgets = forCatalogue(screen.Widgets, client.Catalogue)
	return screen, nil
}

// home: one shelf per top-level track (a track no other track
// contains) with its first parts in order, a title that opens the track and,
// when it has more parts than the row shows, a "See all" tile,
// then a shelf of decks that are in no track. A nested track shows as one
// tile.
func (s *ScreenService) home(ctx context.Context) (*pb.Screen, error) {
	cat, err := s.catalogue(ctx)
	if err != nil {
		return nil, err
	}
	r := s.reading(ctx, cat)
	// No header widget: the app's own bar already says REL.
	screen := &pb.Screen{Name: ScreenHome, Title: "REL"}
	if row := s.continueShelf(ctx, cat, r); row != nil {
		screen.Widgets = append(screen.Widgets, row)
	}
	for _, t := range pinnedFirst(cat.topLevel(), s.pinned) {
		trackID := t.GetTrack().GetTrackId()
		var items []*pb.ShelfItem
		for i, step := range t.GetTrack().GetSteps() {
			if item := cat.shelfItem(step, i+1, trackID, r); item != nil {
				items = append(items, item)
			}
		}
		if len(items) == 0 {
			continue
		}
		row := shelf("track:"+trackID, t.GetTrack().GetTitle(), items[:min(len(items), HomeRowLimit)])
		openTrack := openScreen(ScreenTrack, map[string]string{ParamTrackID: trackID})
		row.GetShelf().TitleAction = openTrack
		if len(items) > HomeRowLimit {
			row.GetShelf().More = &pb.Button{Label: "See all " + plural(len(items), "part"), Action: openTrack}
		}
		screen.Widgets = append(screen.Widgets, row)
	}
	inTrack := cat.decksInAnyTrack()
	var loose []*pb.ShelfItem
	for _, d := range cat.deckList {
		if !inTrack[d.GetDeckId()] {
			loose = append(loose, &pb.ShelfItem{Kind: &pb.ShelfItem_Deck{Deck: cat.deckThumbnail(d, 0, "", r)}})
		}
	}
	if len(loose) > 0 {
		screen.Widgets = append(screen.Widgets, shelf("more", "More decks", loose))
	}
	if len(screen.Widgets) == 0 {
		screen.Widgets = append(screen.Widgets, &pb.Widget{Id: "empty", Kind: &pb.Widget_EmptyState{EmptyState: &pb.EmptyStateWidget{
			Message: "No decks yet. Check back soon.",
		}}})
	}
	return screen, nil
}

// track: a track's steps as a numbered list, like the episodes of a series.
func (s *ScreenService) track(ctx context.Context, trackID string) (*pb.Screen, error) {
	if trackID == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("screen %s needs param %s", ScreenTrack, ParamTrackID))
	}
	res, err := s.knowledge.GetPublishedTrack(ctx, &kpb.GetPublishedTrackRequest{TrackId: trackID})
	if status.Code(err) == codes.NotFound {
		return unavailable(ScreenTrack, "This track isn't available."), nil
	}
	if err != nil {
		return nil, fromKnowledge(err)
	}
	r := &reading{}
	if s.learning != nil && learnerFrom(ctx) != "" {
		cat, err := s.catalogue(ctx)
		if err != nil {
			return nil, err
		}
		r = s.reading(ctx, cat)
	}
	var (
		steps []*pb.Step
		next  *pb.Step // the first part not yet read
	)
	for i, st := range res.GetSteps() {
		n := int32(i + 1)
		switch item := st.GetItem().(type) {
		case *kpb.PublishedTrackStep_Deck:
			d := item.Deck
			steps = append(steps, &pb.Step{Number: n, Title: d.GetTitle(), Facts: deckFacts(d), ReadState: r.deck(d.GetDeckId()),
				Action: openScreen(ScreenDeck, map[string]string{ParamDeckID: d.GetDeckId(), ParamTrackID: trackID})})
		case *kpb.PublishedTrackStep_Track:
			t := item.Track
			steps = append(steps, &pb.Step{Number: n, Title: t.GetTrack().GetTitle(), Facts: trackFacts(t), IsTrack: true,
				ReadState: r.track(t.GetTrack().GetTrackId()),
				Action:    openScreen(ScreenTrack, map[string]string{ParamTrackID: t.GetTrack().GetTrackId()})})
		}
		if len(steps) > 0 && next == nil && !steps[len(steps)-1].GetReadState().GetRead() {
			next = steps[len(steps)-1]
		}
	}
	title := res.GetTrack().GetTitle()
	subtitle := plural(len(steps), "part") + " · " + minutes(res.GetStats().GetEstimatedMinutes())
	header := &pb.HeaderWidget{Title: title, Back: openScreen(ScreenHome, nil)}
	if rs := r.track(trackID); rs != nil {
		subtitle += " · " + rs.GetLabel()
		// Once started, the track offers the first part not yet read.
		if rs.GetInProgress() && next != nil {
			header.Action = &pb.Button{Label: "Continue: " + next.GetTitle(), Action: next.GetAction()}
		}
	}
	header.Subtitle = subtitle
	return &pb.Screen{Name: ScreenTrack, Title: title, Widgets: []*pb.Widget{
		{Id: "header", Kind: &pb.Widget_Header{Header: header}},
		{Id: "steps", Kind: &pb.Widget_StepList{StepList: &pb.StepListWidget{Steps: steps}}},
	}}, nil
}

// deck: the deck reader. Read as part of a track, "close" returns to the
// track and "finish" carries it on. Opened from another deck's further
// reading (trail), "close" and "back" return to the card it came from. A
// deck that is not published gets an empty state, so the app needs no
// special case.
func (s *ScreenService) deck(ctx context.Context, deckID, trackID string, trail []trailStep) (*pb.Screen, error) {
	res, screen, err := s.publishedDeck(ctx, ScreenDeck, deckID)
	if res == nil {
		return screen, err
	}
	d := res.GetDeck()
	var assetIDs []string
	for _, c := range res.GetCards() {
		for _, m := range c.GetMediaItems() {
			assetIDs = append(assetIDs, mediaAssets(m)...)
		}
	}
	audio := map[string]*kpb.CardAudio{}
	for _, a := range res.GetAudio() {
		audio[a.GetCardId()] = a
		assetIDs = append(assetIDs, a.GetAssetId())
	}
	urls, err := s.mediaURLs(ctx, assetIDs)
	if err != nil {
		return nil, err
	}
	// Further reading opens with the way back to the card it is on.
	cardNumber := map[string]int{}
	for i, c := range res.GetCards() {
		if _, ok := cardNumber[c.GetCardId()]; !ok {
			cardNumber[c.GetCardId()] = i + 1
		}
	}
	wayBack := func(cardID string) []trailStep {
		here := trailStep{deckID: d.GetDeckId(), card: max(cardNumber[cardID], 1), trackID: trackID}
		return append(slices.Clone(trail), here)
	}
	further := map[string][]*pb.Button{}
	for _, f := range res.GetFurtherReading() {
		further[f.GetCardId()] = append(further[f.GetCardId()], &pb.Button{
			Label:  f.GetDeckTitle(),
			Action: openScreen(ScreenDeck, withTrail(map[string]string{ParamDeckID: f.GetDeckId()}, wayBack(f.GetCardId()))),
		})
	}
	previews, err := s.furtherDecks(ctx, res.GetFurtherReading(), wayBack)
	if err != nil {
		return nil, err
	}
	cards := make([]*pb.ReaderCard, len(res.GetCards()))
	for i, c := range res.GetCards() {
		cards[i] = &pb.ReaderCard{
			CardId:         c.GetCardId(),
			Version:        c.GetVersion(),
			MediaItems:     c.GetMediaItems(),
			Citations:      c.GetProvenance().GetCitations(),
			FurtherReading: further[c.GetCardId()],
			FurtherDecks:   previews[c.GetCardId()],
			Headline:       headline(c),
		}
		if a := audio[c.GetCardId()]; a != nil && a.GetVersion() == c.GetVersion() {
			cards[i].AudioAssetId, cards[i].AudioDurationMs = a.GetAssetId(), a.GetDurationMs()
		}
	}
	closeTo := openScreen(ScreenHome, nil)
	if trackID != "" {
		closeTo = openScreen(ScreenTrack, map[string]string{ParamTrackID: trackID})
	}
	var back *pb.Button
	if len(trail) > 0 {
		cat, err := s.catalogue(ctx)
		if err != nil {
			return nil, err
		}
		back = cat.backButton(trail)
		closeTo = back.GetAction()
	}
	return &pb.Screen{Name: ScreenDeck, Title: d.GetTitle(), Widgets: []*pb.Widget{
		{Id: "reader", Kind: &pb.Widget_DeckReader{DeckReader: &pb.DeckReaderWidget{
			DeckId:           d.GetDeckId(),
			Version:          d.GetVersion(),
			Title:            d.GetTitle(),
			Cards:            cards,
			AssetUrls:        urls,
			EstimatedMinutes: res.GetStats().GetEstimatedMinutes(),
			Finish:           openScreen(ScreenDeckFinish, withTrail(withTrack(map[string]string{ParamDeckID: d.GetDeckId()}, trackID), trail)),
			Close:            closeTo,
			Back:             back,
			Ask:              askConfig(),
			StartIndex:       s.startIndex(ctx, d.GetDeckId(), d.GetVersion()),
		}}},
	}}, nil
}

// deck_finish: what the reader sees after the last card. Read as part of a
// track, it offers the next deck in the track (nested tracks flattened).
// Opened from further reading, it leads back to the card it came from.
// Decks the reader chose to read after this one come first, as "Up next".
func (s *ScreenService) deckFinish(ctx context.Context, deckID, trackID string, trail []trailStep, later []string) (*pb.Screen, error) {
	res, screen, err := s.publishedDeck(ctx, ScreenDeckFinish, deckID)
	if res == nil {
		return screen, err
	}
	d := res.GetDeck()
	// Ids are unique only within their card or deck.
	var cardChecks, deckChecks []*pb.FinishCheck
	for _, card := range res.GetCards() {
		for _, c := range card.GetChecks() {
			cardChecks = append(cardChecks, &pb.FinishCheck{Id: card.GetCardId() + ":" + c.GetId(), Prompt: c.GetPrompt(), Answer: c.GetAnswer()})
		}
	}
	for _, c := range d.GetChecks() {
		deckChecks = append(deckChecks, &pb.FinishCheck{Id: "deck:" + c.GetId(), Prompt: c.GetPrompt(), Answer: c.GetAnswer()})
	}
	checks := pickChecks(cardChecks, deckChecks, FinishCheckLimit)

	message := plural(int(res.GetStats().GetCardCount()), "card") + " · " + minutes(res.GetStats().GetEstimatedMinutes())
	again := openScreen(ScreenDeck, withTrail(withTrack(map[string]string{ParamDeckID: d.GetDeckId()}, trackID), trail))
	actions := []*pb.Button{{Label: "Back to home", Action: openScreen(ScreenHome, nil)}, {Label: "Read again", Action: again}}

	if len(trail) > 0 {
		cat, err := s.catalogue(ctx)
		if err != nil {
			return nil, err
		}
		back := cat.backButton(trail)
		back.Label = "Back to " + back.GetLabel()
		actions = []*pb.Button{back, {Label: "Read again", Action: again}, {Label: "Back to home", Action: openScreen(ScreenHome, nil)}}
	} else if trackID != "" {
		cat, err := s.catalogue(ctx)
		if err != nil {
			return nil, err
		}
		if t, ok := cat.tracks[trackID]; ok {
			backToTrack := &pb.Button{Label: "Back to " + t.GetTrack().GetTitle(), Action: openScreen(ScreenTrack, map[string]string{ParamTrackID: trackID})}
			if next := cat.nextDeck(trackID, d.GetDeckId()); next != nil {
				actions = []*pb.Button{
					{Label: "Next: " + next.GetTitle(), Action: openScreen(ScreenDeck, map[string]string{ParamDeckID: next.GetDeckId(), ParamTrackID: trackID})},
					backToTrack,
					{Label: "Read again", Action: again},
				}
			} else {
				message += ". That was the last part of " + t.GetTrack().GetTitle() + "."
				actions = []*pb.Button{backToTrack, {Label: "Back to home", Action: openScreen(ScreenHome, nil)}}
			}
		}
	}

	if len(later) > 0 {
		cat, err := s.catalogue(ctx)
		if err != nil {
			return nil, err
		}
		if next := cat.upNext(later); next != nil {
			actions = append([]*pb.Button{next}, actions...)
		}
	}

	return &pb.Screen{Name: ScreenDeckFinish, Title: d.GetTitle(), Widgets: []*pb.Widget{
		{Id: "finish", Kind: &pb.Widget_Finish{Finish: &pb.FinishWidget{
			DeckId:  d.GetDeckId(),
			Title:   "You finished " + d.GetTitle(),
			Message: message,
			Checks:  checks,
			Actions: actions,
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
		return nil, unavailable(name, "This deck isn't available."), nil
	}
	if err != nil {
		return nil, nil, fromKnowledge(err)
	}
	return res, nil, nil
}

func unavailable(name, message string) *pb.Screen {
	return &pb.Screen{Name: name, Title: "Not found", Widgets: []*pb.Widget{
		{Id: "empty", Kind: &pb.Widget_EmptyState{EmptyState: &pb.EmptyStateWidget{
			Message: message,
			Action:  &pb.Button{Label: "Back to home", Action: openScreen(ScreenHome, nil)},
		}}},
	}}
}

// catalogue is every published track and deck, with download URLs for deck
// covers: three calls.
type catalogue struct {
	trackList []*kpb.PublishedTrackSummary
	tracks    map[string]*kpb.PublishedTrackSummary
	deckList  []*kpb.PublishedDeckSummary
	decks     map[string]*kpb.PublishedDeckSummary
	covers    map[string]string // asset id -> download URL
}

func (s *ScreenService) catalogue(ctx context.Context) (*catalogue, error) {
	tracks, err := s.knowledge.ListPublishedTracks(ctx, &kpb.ListPublishedTracksRequest{})
	if err != nil {
		return nil, fromKnowledge(err)
	}
	decks, err := s.knowledge.ListPublishedDecks(ctx, &kpb.ListPublishedDecksRequest{})
	if err != nil {
		return nil, fromKnowledge(err)
	}
	c := &catalogue{trackList: tracks.GetTracks(), tracks: map[string]*kpb.PublishedTrackSummary{},
		deckList: decks.GetDecks(), decks: map[string]*kpb.PublishedDeckSummary{}}
	for _, t := range c.trackList {
		c.tracks[t.GetTrack().GetTrackId()] = t
	}
	var covers []string
	for _, d := range c.deckList {
		c.decks[d.GetDeckId()] = d
		if id := d.GetCoverAssetId(); id != "" {
			covers = append(covers, id)
		}
	}
	if c.covers, err = s.mediaURLs(ctx, covers); err != nil {
		return nil, err
	}
	return c, nil
}

// mediaURLs asks Knowledge for download URLs, skipping the call when there
// is nothing to sign.
func (s *ScreenService) mediaURLs(ctx context.Context, assetIDs []string) (map[string]string, error) {
	if len(assetIDs) == 0 {
		return map[string]string{}, nil
	}
	res, err := s.knowledge.GetMediaURLs(ctx, &kpb.GetMediaURLsRequest{AssetIds: assetIDs})
	if err != nil {
		return nil, fromKnowledge(err)
	}
	return res.GetUrls(), nil
}

// mediaAssets is every stored file a media item uses.
func mediaAssets(m *kpb.MediaItem) []string {
	var ids []string
	add := func(id string) {
		if id != "" {
			ids = append(ids, id)
		}
	}
	switch c := m.GetContent().(type) {
	case *kpb.MediaItem_Image:
		add(c.Image.GetAssetId())
	case *kpb.MediaItem_Video:
		add(c.Video.GetAssetId())
		add(c.Video.GetPosterAssetId())
	case *kpb.MediaItem_Audio:
		add(c.Audio.GetAssetId())
	case *kpb.MediaItem_Interactive:
		add(c.Interactive.GetAssetId())
	}
	return ids
}

// topLevel is every track no other published track contains, in publishing
// order.
func (c *catalogue) topLevel() []*kpb.PublishedTrackSummary {
	nested := map[string]bool{}
	for _, t := range c.trackList {
		for _, st := range t.GetTrack().GetSteps() {
			if st.GetKind() == kpb.TrackStepKind_TRACK_STEP_KIND_TRACK {
				nested[st.GetId()] = true
			}
		}
	}
	var out []*kpb.PublishedTrackSummary
	for _, t := range c.trackList {
		if !nested[t.GetTrack().GetTrackId()] {
			out = append(out, t)
		}
	}
	return out
}

// pinnedFirst orders tracks with pinned titles first (in pinned order), then
// the rest in their existing order.
func pinnedFirst(tracks []*kpb.PublishedTrackSummary, pinned []string) []*kpb.PublishedTrackSummary {
	rank := make(map[string]int, len(pinned))
	for i, title := range pinned {
		if _, seen := rank[title]; !seen {
			rank[title] = i
		}
	}
	out := slices.Clone(tracks)
	slices.SortStableFunc(out, func(a, b *kpb.PublishedTrackSummary) int {
		ra, okA := rank[a.GetTrack().GetTitle()]
		rb, okB := rank[b.GetTrack().GetTitle()]
		switch {
		case okA && okB:
			return ra - rb
		case okA:
			return -1
		case okB:
			return 1
		}
		return 0
	})
	return out
}

// flatten returns a track's decks in reading order, nested tracks expanded.
// Knowledge already refuses cycles; seen guards against one anyway.
func (c *catalogue) flatten(trackID string, seen map[string]bool) []string {
	if seen[trackID] {
		return nil
	}
	seen[trackID] = true
	var out []string
	for _, st := range c.tracks[trackID].GetTrack().GetSteps() {
		if st.GetKind() == kpb.TrackStepKind_TRACK_STEP_KIND_TRACK {
			out = append(out, c.flatten(st.GetId(), seen)...)
		} else {
			out = append(out, st.GetId())
		}
	}
	return out
}

func (c *catalogue) decksInAnyTrack() map[string]bool {
	in := map[string]bool{}
	for _, t := range c.trackList {
		for _, st := range t.GetTrack().GetSteps() {
			if st.GetKind() == kpb.TrackStepKind_TRACK_STEP_KIND_DECK {
				in[st.GetId()] = true
			}
		}
	}
	return in
}

// nextDeck is the published deck after deckID in the track's reading order,
// or nil when deckID is the last (or not in the track).
func (c *catalogue) nextDeck(trackID, deckID string) *kpb.PublishedDeckSummary {
	decks := c.flatten(trackID, map[string]bool{})
	for i, id := range decks {
		if id != deckID {
			continue
		}
		for _, next := range decks[i+1:] {
			if d, ok := c.decks[next]; ok {
				return d
			}
		}
		return nil
	}
	return nil
}

// shelfItem is one step of a track on a home shelf: a deck read as part of
// the track, or a nested track as one tile.
func (c *catalogue) shelfItem(step *kpb.TrackStep, part int, trackID string, r *reading) *pb.ShelfItem {
	if step.GetKind() == kpb.TrackStepKind_TRACK_STEP_KIND_TRACK {
		t, ok := c.tracks[step.GetId()]
		if !ok {
			return nil
		}
		return &pb.ShelfItem{Kind: &pb.ShelfItem_Track{Track: &pb.TrackThumbnail{
			TrackId:   t.GetTrack().GetTrackId(),
			Title:     t.GetTrack().GetTitle(),
			Cover:     &pb.Cover{Tone: tone(t.GetTrack().GetTrackId()), ImageUrl: c.trackCover(t.GetTrack().GetTrackId())},
			Facts:     append([]string{fmt.Sprintf("Part %d", part)}, trackFacts(t)...),
			Action:    openScreen(ScreenTrack, map[string]string{ParamTrackID: t.GetTrack().GetTrackId()}),
			ReadState: r.track(t.GetTrack().GetTrackId()),
		}}}
	}
	d, ok := c.decks[step.GetId()]
	if !ok {
		return nil
	}
	return &pb.ShelfItem{Kind: &pb.ShelfItem_Deck{Deck: c.deckThumbnail(d, part, trackID, r)}}
}

// trackCover is the cover image of the track's first deck that has one, so
// a series looks like its first part.
func (c *catalogue) trackCover(trackID string) string {
	for _, id := range c.flatten(trackID, map[string]bool{}) {
		if url := c.covers[c.decks[id].GetCoverAssetId()]; url != "" {
			return url
		}
	}
	return ""
}

// deckThumbnail draws a deck, with its cover image when it has one; part > 0
// numbers it within trackID.
func (c *catalogue) deckThumbnail(d *kpb.PublishedDeckSummary, part int, trackID string, r *reading) *pb.DeckThumbnail {
	facts := deckFacts(d)
	if part > 0 {
		facts = append([]string{fmt.Sprintf("Part %d", part)}, facts...)
	}
	return &pb.DeckThumbnail{
		DeckId:    d.GetDeckId(),
		Title:     d.GetTitle(),
		Cover:     &pb.Cover{Tone: coverTone(d), ImageUrl: c.covers[d.GetCoverAssetId()]},
		Facts:     facts,
		Tags:      d.GetTags(),
		Action:    openScreen(ScreenDeck, withTrack(map[string]string{ParamDeckID: d.GetDeckId()}, trackID)),
		ReadState: r.deck(d.GetDeckId()),
	}
}

// parentTracks maps each deck to the first track that lists it as a step, so
// a deck resumed from home is read in its track.
func (c *catalogue) parentTracks() map[string]string {
	out := map[string]string{}
	for _, t := range c.trackList {
		for _, st := range t.GetTrack().GetSteps() {
			if _, seen := out[st.GetId()]; !seen && st.GetKind() == kpb.TrackStepKind_TRACK_STEP_KIND_DECK {
				out[st.GetId()] = t.GetTrack().GetTrackId()
			}
		}
	}
	return out
}

func deckFacts(d *kpb.PublishedDeckSummary) []string {
	return []string{plural(int(d.GetStats().GetCardCount()), "card"), minutes(d.GetStats().GetEstimatedMinutes())}
}

func trackFacts(t *kpb.PublishedTrackSummary) []string {
	return []string{plural(int(t.GetStats().GetDeckCount()), "deck"), minutes(t.GetStats().GetEstimatedMinutes())}
}

func shelf(id, title string, items []*pb.ShelfItem) *pb.Widget {
	return &pb.Widget{Id: id, Kind: &pb.Widget_Shelf{Shelf: &pb.ShelfWidget{Title: title, Items: items}}}
}

func openScreen(name string, params map[string]string) *pb.Action {
	return &pb.Action{Kind: &pb.Action_OpenScreen{OpenScreen: &pb.OpenScreen{Name: name, Params: params}}}
}

// withTrack adds the track context to params when there is one.
func withTrack(params map[string]string, trackID string) map[string]string {
	if trackID != "" {
		params[ParamTrackID] = trackID
	}
	return params
}

// coverTone colours a generated cover by the deck's first tag (decks on one
// subject look related), or by the deck id when it has no tags. Stable, so a
// cover never changes colour between visits.
func coverTone(d *kpb.PublishedDeckSummary) int32 {
	if len(d.GetTags()) > 0 {
		return tone(d.GetTags()[0])
	}
	return tone(d.GetDeckId())
}

func tone(key string) int32 {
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
	case *pb.Widget_Header, *pb.Widget_Shelf, *pb.Widget_Text, *pb.Widget_DeckReader, *pb.Widget_Finish,
		*pb.Widget_EmptyState, *pb.Widget_StepList:
		return 1 // step lists arrived before any app shipped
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
