package domain

import (
	"errors"
	"fmt"
	"strings"
)

// ItemStatus is the creator's decision on one proposal item.
type ItemStatus string

const (
	ItemPending   ItemStatus = "pending"
	ItemAccepted  ItemStatus = "accepted"
	ItemEdited    ItemStatus = "edited" // accepted after the creator changed it
	ItemDiscarded ItemStatus = "discarded"
)

func (s ItemStatus) IsValid() bool {
	switch s {
	case ItemPending, ItemAccepted, ItemEdited, ItemDiscarded:
		return true
	}
	return false
}

// Applies reports whether the item should become a Knowledge draft.
func (s ItemStatus) Applies() bool { return s == ItemAccepted || s == ItemEdited }

// Proposal is a relify job's output: proposed tags, cards, relations, decks
// and tracks, generated against a relify spec version by a model. Items refer
// to each other by key; once applied, each records the Knowledge id it became.
type Proposal struct {
	ID          string `yaml:"id" json:"id" bson:"id"`
	SpecVersion string `yaml:"spec_version" json:"specVersion" bson:"specVersion"`
	Model       string `yaml:"model" json:"model" bson:"model"`

	Sources   []*Source           `yaml:"sources" json:"sources" bson:"sources"`
	Tags      []*ProposedTag      `yaml:"tags,omitempty" json:"tags,omitempty" bson:"tags,omitempty"`
	Cards     []*ProposedCard     `yaml:"cards" json:"cards" bson:"cards"`
	Relations []*ProposedRelation `yaml:"relations,omitempty" json:"relations,omitempty" bson:"relations,omitempty"`
	Decks     []*ProposedDeck     `yaml:"decks,omitempty" json:"decks,omitempty" bson:"decks,omitempty"`
	Tracks    []*ProposedTrack    `yaml:"tracks,omitempty" json:"tracks,omitempty" bson:"tracks,omitempty"`
}

// ProposedTag is a tag the proposal needs. Tags are a reviewed list; a tag
// that already exists is simply used.
type ProposedTag struct {
	Slug   string     `yaml:"slug" json:"slug" bson:"slug"`
	Name   string     `yaml:"name" json:"name" bson:"name"`
	Status ItemStatus `yaml:"status" json:"status" bson:"status"`
}

// ProposedCard is a card to create: media items, tags and citations.
type ProposedCard struct {
	Key         string           `yaml:"key" json:"key" bson:"key"`
	Status      ItemStatus       `yaml:"status" json:"status" bson:"status"`
	KnowledgeID string           `yaml:"knowledge_id,omitempty" json:"knowledgeId,omitempty" bson:"knowledgeId,omitempty"`
	Tags        []string         `yaml:"tags,omitempty" json:"tags,omitempty" bson:"tags,omitempty"`
	Items       []*ProposedMedia `yaml:"items" json:"items" bson:"items"`
	Citations   []*Citation      `yaml:"citations" json:"citations" bson:"citations"`
	// Checks recall this card's idea; they travel with the card into every
	// deck that reuses it.
	Checks []*Check `yaml:"checks,omitempty" json:"checks,omitempty" bson:"checks,omitempty"`
	// Spoken is the card written to be heard (relify spec, "Spoken
	// scripts"): plain text that becomes the card's narration in Knowledge.
	Spoken string `yaml:"spoken,omitempty" json:"spoken,omitempty" bson:"spoken,omitempty"`
}

// ProposedMedia is one media item of a proposed card. It has the same shape
// as a Knowledge card's media item: exactly one template is set, and a card
// holds any number of items in any order. Research keeps its own copy of the
// shape; applying a proposal translates it into Knowledge's.
type ProposedMedia struct {
	Text        string               `yaml:"text,omitempty" json:"text,omitempty" bson:"text,omitempty"` // restricted Markdown
	Image       *ProposedImage       `yaml:"image,omitempty" json:"image,omitempty" bson:"image,omitempty"`
	Video       *ProposedVideo       `yaml:"video,omitempty" json:"video,omitempty" bson:"video,omitempty"`
	Audio       *ProposedAudio       `yaml:"audio,omitempty" json:"audio,omitempty" bson:"audio,omitempty"`
	Interactive *ProposedInteractive `yaml:"interactive,omitempty" json:"interactive,omitempty" bson:"interactive,omitempty"`
	Diagram     *ProposedDiagram     `yaml:"diagram,omitempty" json:"diagram,omitempty" bson:"diagram,omitempty"`
}

// ProposedAsset is a file the proposal brings in. File is where it comes
// from (a path in the repo); AssetID is set once it has been uploaded to
// Knowledge, which happens outside Research (relify uploads, Research never
// reads files).
type ProposedAsset struct {
	File    string `yaml:"file,omitempty" json:"file,omitempty" bson:"file,omitempty"`
	AssetID string `yaml:"asset_id,omitempty" json:"assetId,omitempty" bson:"assetId,omitempty"`
}

// Uploaded reports whether the file is in Knowledge.
func (a *ProposedAsset) Uploaded() bool { return a != nil && a.AssetID != "" }

func (a *ProposedAsset) validate() error {
	if a.File == "" && a.AssetID == "" {
		return errors.New("a file (or the asset id of an uploaded one) is required")
	}
	return nil
}

// ProposedImage: Alt is the text equivalent; Credit names who made the file
// and its licence, and is required in a proposal (a picture brought in from
// elsewhere must say where it is from).
type ProposedImage struct {
	ProposedAsset `yaml:",inline" json:",inline" bson:",inline"`
	Alt           string `yaml:"alt" json:"alt" bson:"alt"`
	Caption       string `yaml:"caption,omitempty" json:"caption,omitempty" bson:"caption,omitempty"`
	Credit        string `yaml:"credit" json:"credit" bson:"credit"`
}

// ProposedVideo: Transcript is the text equivalent.
type ProposedVideo struct {
	ProposedAsset `yaml:",inline" json:",inline" bson:",inline"`
	Transcript    string         `yaml:"transcript" json:"transcript" bson:"transcript"`
	Caption       string         `yaml:"caption,omitempty" json:"caption,omitempty" bson:"caption,omitempty"`
	Poster        *ProposedAsset `yaml:"poster,omitempty" json:"poster,omitempty" bson:"poster,omitempty"`
	Credit        string         `yaml:"credit" json:"credit" bson:"credit"`
}

// ProposedAudio: Transcript is the text equivalent.
type ProposedAudio struct {
	ProposedAsset `yaml:",inline" json:",inline" bson:",inline"`
	Transcript    string `yaml:"transcript" json:"transcript" bson:"transcript"`
	Credit        string `yaml:"credit" json:"credit" bson:"credit"`
}

// ProposedInteractive: Description is the text equivalent.
type ProposedInteractive struct {
	ProposedAsset `yaml:",inline" json:",inline" bson:",inline"`
	Description   string `yaml:"description" json:"description" bson:"description"`
}

// Assets lists the files the item brings in, so relify can upload them.
func (m *ProposedMedia) Assets() []*ProposedAsset {
	switch {
	case m.Image != nil:
		return []*ProposedAsset{&m.Image.ProposedAsset}
	case m.Video != nil && m.Video.Poster != nil:
		return []*ProposedAsset{&m.Video.ProposedAsset, m.Video.Poster}
	case m.Video != nil:
		return []*ProposedAsset{&m.Video.ProposedAsset}
	case m.Audio != nil:
		return []*ProposedAsset{&m.Audio.ProposedAsset}
	case m.Interactive != nil:
		return []*ProposedAsset{&m.Interactive.ProposedAsset}
	}
	return nil
}

type ProposedDiagram struct {
	Syntax  string `yaml:"syntax" json:"syntax" bson:"syntax"` // "mermaid"
	Source  string `yaml:"source" json:"source" bson:"source"`
	Alt     string `yaml:"alt" json:"alt" bson:"alt"`
	Caption string `yaml:"caption,omitempty" json:"caption,omitempty" bson:"caption,omitempty"`
}

// Citation links a card's content to a location in one of the proposal's
// sources. URL, when set, points at the exact page (e.g. one docs page of a
// docs site source).
type Citation struct {
	SourceID string `yaml:"source" json:"sourceId" bson:"sourceId"`
	Locator  string `yaml:"locator" json:"locator" bson:"locator"`
	URL      string `yaml:"url,omitempty" json:"url,omitempty" bson:"url,omitempty"`
	Excerpt  string `yaml:"excerpt,omitempty" json:"excerpt,omitempty" bson:"excerpt,omitempty"`
}

// NodeKind is what a relation endpoint is.
type NodeKind string

const (
	NodeCard NodeKind = "card"
	NodeDeck NodeKind = "deck"
)

// NodeRef is a relation endpoint: a proposed item (Key) or something already
// in Knowledge (ExistingID). Exactly one is set.
type NodeRef struct {
	Kind       NodeKind `yaml:"kind" json:"kind" bson:"kind"`
	Key        string   `yaml:"key,omitempty" json:"key,omitempty" bson:"key,omitempty"`
	ExistingID string   `yaml:"existing_id,omitempty" json:"existingId,omitempty" bson:"existingId,omitempty"`
}

func (n NodeRef) String() string {
	if n.Key != "" {
		return string(n.Kind) + ":" + n.Key
	}
	return string(n.Kind) + ":existing:" + n.ExistingID
}

// ProposedRelation reads "From <type> To", e.g. "props requires components".
// Knowledge owns the relation types and checks them.
type ProposedRelation struct {
	Key         string     `yaml:"key" json:"key" bson:"key"`
	Status      ItemStatus `yaml:"status" json:"status" bson:"status"`
	KnowledgeID string     `yaml:"knowledge_id,omitempty" json:"knowledgeId,omitempty" bson:"knowledgeId,omitempty"`
	Type        string     `yaml:"type" json:"type" bson:"type"`
	From        NodeRef    `yaml:"from" json:"from" bson:"from"`
	To          NodeRef    `yaml:"to" json:"to" bson:"to"`
}

// ProposedDeck is a deck to create from proposed cards (by key, in reading
// order). A card key may appear in several decks: card reuse.
type ProposedDeck struct {
	Key         string     `yaml:"key" json:"key" bson:"key"`
	Status      ItemStatus `yaml:"status" json:"status" bson:"status"`
	KnowledgeID string     `yaml:"knowledge_id,omitempty" json:"knowledgeId,omitempty" bson:"knowledgeId,omitempty"`
	Title       string     `yaml:"title" json:"title" bson:"title"`
	Tags        []string   `yaml:"tags,omitempty" json:"tags,omitempty" bson:"tags,omitempty"`
	Cards       []string   `yaml:"cards" json:"cards" bson:"cards"`
	// Checks connect several of the deck's cards; questions about one card's
	// idea belong on that card.
	Checks []*Check `yaml:"checks,omitempty" json:"checks,omitempty" bson:"checks,omitempty"`
}

type Check struct {
	ID     string `yaml:"id" json:"id" bson:"id"`
	Prompt string `yaml:"prompt" json:"prompt" bson:"prompt"`
	Answer string `yaml:"answer" json:"answer" bson:"answer"`
}

// ProposedTrack is a track whose steps are proposed decks and proposed
// tracks (by key, in reading order). Tracks nest: a series is a track of
// decks, a path a track of tracks and decks.
type ProposedTrack struct {
	Key         string          `yaml:"key" json:"key" bson:"key"`
	Status      ItemStatus      `yaml:"status" json:"status" bson:"status"`
	KnowledgeID string          `yaml:"knowledge_id,omitempty" json:"knowledgeId,omitempty" bson:"knowledgeId,omitempty"`
	Title       string          `yaml:"title" json:"title" bson:"title"`
	Steps       []*ProposedStep `yaml:"steps" json:"steps" bson:"steps"`
}

// ProposedStep is one track step: exactly one of Deck and Track (keys in
// this proposal) or ExistingDeck and ExistingTrack (ids already in
// Knowledge, such as a track published by an earlier proposal).
type ProposedStep struct {
	Deck          string `yaml:"deck,omitempty" json:"deck,omitempty" bson:"deck,omitempty"`
	Track         string `yaml:"track,omitempty" json:"track,omitempty" bson:"track,omitempty"`
	ExistingDeck  string `yaml:"existing_deck,omitempty" json:"existingDeck,omitempty" bson:"existingDeck,omitempty"`
	ExistingTrack string `yaml:"existing_track,omitempty" json:"existingTrack,omitempty" bson:"existingTrack,omitempty"`
}

// set counts how many of the step's four fields are filled.
func (st *ProposedStep) set() int {
	n := 0
	for _, v := range []string{st.Deck, st.Track, st.ExistingDeck, st.ExistingTrack} {
		if v != "" {
			n++
		}
	}
	return n
}

// Validate checks the proposal is well-formed: identity, sources, unique keys,
// every reference resolves, every card cites a proposal source, decks have
// cards and track steps follow proposed deck requires relations. It does not
// judge content (Knowledge validates drafts; people review them).
func (p *Proposal) Validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if strings.TrimSpace(p.ID) == "" || strings.TrimSpace(p.SpecVersion) == "" || strings.TrimSpace(p.Model) == "" {
		add("proposal: id, spec_version and model are required")
	}
	sources := map[string]bool{}
	for _, s := range p.Sources {
		if err := s.Validate(); err != nil {
			errs = append(errs, err)
		}
		if sources[s.ID] {
			add("source %s appears more than once", s.ID)
		}
		sources[s.ID] = true
	}
	for _, t := range p.Tags {
		if t.Slug == "" || t.Name == "" || !t.Status.IsValid() {
			add("tag %q: slug, name and a valid status are required", t.Slug)
		}
	}

	cards := map[string]bool{}
	for _, c := range p.Cards {
		if c.Key == "" || cards[c.Key] {
			add("card %q: key is missing or repeated", c.Key)
		}
		cards[c.Key] = true
		if !c.Status.IsValid() {
			add("card %s: unknown status %q", c.Key, c.Status)
		}
		if len(c.Items) == 0 {
			add("card %s: at least one media item is required", c.Key)
		}
		for i, m := range c.Items {
			if err := m.validate(); err != nil {
				add("card %s item %d: %v", c.Key, i+1, err)
			}
		}
		if len(c.Citations) == 0 {
			add("card %s: every proposed card cites at least one source", c.Key)
		}
		for _, ct := range c.Citations {
			if !sources[ct.SourceID] {
				add("card %s: cites unknown source %q", c.Key, ct.SourceID)
			}
			if strings.TrimSpace(ct.Locator) == "" {
				add("card %s: citation of %s needs a locator", c.Key, ct.SourceID)
			}
		}
		if err := validateChecks(c.Checks); err != nil {
			add("card %s: %v", c.Key, err)
		}
	}

	decks := map[string]bool{}
	for _, d := range p.Decks {
		if d.Key == "" || decks[d.Key] {
			add("deck %q: key is missing or repeated", d.Key)
		}
		decks[d.Key] = true
		if !d.Status.IsValid() {
			add("deck %s: unknown status %q", d.Key, d.Status)
		}
		if strings.TrimSpace(d.Title) == "" || len(d.Cards) == 0 {
			add("deck %s: a title and at least one card are required", d.Key)
		}
		for _, k := range d.Cards {
			if !cards[k] {
				add("deck %s: unknown card %q", d.Key, k)
			}
		}
		if err := validateChecks(d.Checks); err != nil {
			add("deck %s: %v", d.Key, err)
		}
	}

	known := map[NodeKind]map[string]bool{NodeCard: cards, NodeDeck: decks}
	relKeys := map[string]bool{}
	var deckRequires [][2]string // (from, to): from requires to
	for _, r := range p.Relations {
		if r.Key == "" || relKeys[r.Key] {
			add("relation %q: key is missing or repeated", r.Key)
		}
		relKeys[r.Key] = true
		if !r.Status.IsValid() || r.Type == "" {
			add("relation %s: a valid status and a type are required", r.Key)
		}
		for _, n := range []NodeRef{r.From, r.To} {
			if err := n.validate(known); err != nil {
				add("relation %s: %v", r.Key, err)
			}
		}
		if r.Type == "requires" && r.From.Kind == NodeDeck && r.To.Kind == NodeDeck && r.From.Key != "" && r.To.Key != "" {
			deckRequires = append(deckRequires, [2]string{r.From.Key, r.To.Key})
		}
	}

	tracks := map[string]*ProposedTrack{}
	for _, t := range p.Tracks {
		if t.Key == "" || tracks[t.Key] != nil {
			add("track %q: key is missing or repeated", t.Key)
		}
		tracks[t.Key] = t
	}
	for _, t := range p.Tracks {
		if !t.Status.IsValid() || strings.TrimSpace(t.Title) == "" || len(t.Steps) == 0 {
			add("track %s: a valid status, a title and steps are required", t.Key)
		}
		for i, st := range t.Steps {
			switch {
			case st == nil || st.set() != 1:
				add("track %s step %d: set exactly one of deck, track, existing_deck and existing_track", t.Key, i+1)
			case st.Deck != "" && !decks[st.Deck]:
				add("track %s: unknown deck %q", t.Key, st.Deck)
			case st.Track != "" && tracks[st.Track] == nil:
				add("track %s: unknown track %q", t.Key, st.Track)
			}
		}
	}
	if len(errs) == 0 {
		for _, t := range p.Tracks {
			order, err := p.flatten(t.Key, tracks)
			if err != nil {
				add("track %s: %v", t.Key, err)
				continue
			}
			pos := map[string]int{}
			for i, k := range order {
				pos[k] = i
			}
			for _, r := range deckRequires {
				from, okFrom := pos[r[0]]
				to, okTo := pos[r[1]]
				if okFrom && okTo && to > from {
					add("track %s: deck %s requires deck %s, so %s must come first", t.Key, r[0], r[1], r[1])
				}
			}
		}
	}
	return errors.Join(errs...)
}

// flatten returns a proposed track's deck keys in reading order, nested
// tracks expanded; it fails on a track that contains itself or a deck
// reached twice.
func (p *Proposal) flatten(key string, tracks map[string]*ProposedTrack) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	onPath := map[string]bool{}
	var walk func(k string) error
	walk = func(k string) error {
		if onPath[k] {
			return fmt.Errorf("track %s contains itself", k)
		}
		onPath[k] = true
		defer delete(onPath, k)
		for _, st := range tracks[k].Steps {
			if st.Track != "" {
				if err := walk(st.Track); err != nil {
					return err
				}
				continue
			}
			if st.Deck == "" {
				continue // an existing deck or track: its contents are not in the proposal
			}
			if seen[st.Deck] {
				return fmt.Errorf("deck %s appears more than once", st.Deck)
			}
			seen[st.Deck] = true
			out = append(out, st.Deck)
		}
		return nil
	}
	return out, walk(key)
}

// TracksInDependencyOrder returns the tracks with every nested track before
// the tracks that contain it, so each can be created (and published) after
// its steps exist. The proposal must be valid.
func (p *Proposal) TracksInDependencyOrder() []*ProposedTrack {
	byKey := map[string]*ProposedTrack{}
	for _, t := range p.Tracks {
		byKey[t.Key] = t
	}
	var out []*ProposedTrack
	done := map[string]bool{}
	var visit func(t *ProposedTrack)
	visit = func(t *ProposedTrack) {
		if done[t.Key] {
			return
		}
		done[t.Key] = true
		for _, st := range t.Steps {
			if st.Track != "" {
				visit(byKey[st.Track])
			}
		}
		out = append(out, t)
	}
	for _, t := range p.Tracks {
		visit(t)
	}
	return out
}

// ValidateApply checks that everything an applying item depends on also
// applies or is already in Knowledge: a deck's cards, a relation's proposed
// endpoints, a track's decks.
func (p *Proposal) ValidateApply() error {
	if err := p.Validate(); err != nil {
		return err
	}
	ready := map[NodeKind]map[string]bool{NodeCard: {}, NodeDeck: {}}
	for _, c := range p.Cards {
		ready[NodeCard][c.Key] = c.Status.Applies() || c.KnowledgeID != ""
	}
	for _, d := range p.Decks {
		ready[NodeDeck][d.Key] = d.Status.Applies() || d.KnowledgeID != ""
	}
	var errs []error
	for _, d := range p.Decks {
		if !d.Status.Applies() {
			continue
		}
		for _, k := range d.Cards {
			if !ready[NodeCard][k] {
				errs = append(errs, fmt.Errorf("deck %s uses card %s, which is not accepted", d.Key, k))
			}
		}
	}
	for _, r := range p.Relations {
		if !r.Status.Applies() {
			continue
		}
		for _, n := range []NodeRef{r.From, r.To} {
			if n.Key != "" && !ready[n.Kind][n.Key] {
				errs = append(errs, fmt.Errorf("relation %s uses %s, which is not accepted", r.Key, n))
			}
		}
	}
	trackReady := map[string]bool{}
	for _, t := range p.Tracks {
		trackReady[t.Key] = t.Status.Applies() || t.KnowledgeID != ""
	}
	for _, t := range p.Tracks {
		if !t.Status.Applies() {
			continue
		}
		for _, st := range t.Steps {
			if st.Deck != "" && !ready[NodeDeck][st.Deck] {
				errs = append(errs, fmt.Errorf("track %s uses deck %s, which is not accepted", t.Key, st.Deck))
			}
			if st.Track != "" && !trackReady[st.Track] {
				errs = append(errs, fmt.Errorf("track %s uses track %s, which is not accepted", t.Key, st.Track))
			}
		}
	}
	return errors.Join(errs...)
}

// AcceptAll returns a copy with every pending item accepted: the creator
// accepting the whole proposal unchanged. Decisions already made stay.
func (p *Proposal) AcceptAll() *Proposal {
	c := p.Clone()
	accept := func(s *ItemStatus) {
		if *s == ItemPending {
			*s = ItemAccepted
		}
	}
	for _, t := range c.Tags {
		accept(&t.Status)
	}
	for _, x := range c.Cards {
		accept(&x.Status)
	}
	for _, x := range c.Relations {
		accept(&x.Status)
	}
	for _, x := range c.Decks {
		accept(&x.Status)
	}
	for _, x := range c.Tracks {
		accept(&x.Status)
	}
	return c
}

// Clone copies the proposal and its items, so callers can change item
// decisions and Knowledge ids without touching the original. Item content
// (media, citations, checks) is shared: it is never modified.
func (p *Proposal) Clone() *Proposal {
	c := *p
	c.Tags = cloneAll(p.Tags)
	c.Cards = cloneAll(p.Cards)
	c.Relations = cloneAll(p.Relations)
	c.Decks = cloneAll(p.Decks)
	c.Tracks = cloneAll(p.Tracks)
	return &c
}

// PendingFiles lists, once each and in order, the files that cards bring in
// and that are not uploaded to Knowledge yet.
func (p *Proposal) PendingFiles() []string {
	var files []string
	seen := map[string]bool{}
	for _, c := range p.Cards {
		for _, m := range c.Items {
			for _, a := range m.Assets() {
				if !a.Uploaded() && a.File != "" && !seen[a.File] {
					seen[a.File] = true
					files = append(files, a.File)
				}
			}
		}
	}
	return files
}

// WithUploadedFiles returns a copy in which every file named in assetIDs
// (file → Knowledge asset id) is marked uploaded. The original is unchanged.
func (p *Proposal) WithUploadedFiles(assetIDs map[string]string) *Proposal {
	c := p.Clone()
	for _, card := range c.Cards {
		items := make([]*ProposedMedia, len(card.Items))
		for i, m := range card.Items {
			items[i] = m.withUploadedFiles(assetIDs)
		}
		card.Items = items
	}
	return c
}

// withUploadedFiles copies the item and its template, filling in asset ids.
func (m *ProposedMedia) withUploadedFiles(assetIDs map[string]string) *ProposedMedia {
	c := *m
	set := func(a ProposedAsset) ProposedAsset {
		if id, ok := assetIDs[a.File]; ok && a.AssetID == "" {
			a.AssetID = id
		}
		return a
	}
	switch {
	case m.Image != nil:
		img := *m.Image
		img.ProposedAsset = set(img.ProposedAsset)
		c.Image = &img
	case m.Video != nil:
		v := *m.Video
		v.ProposedAsset = set(v.ProposedAsset)
		if v.Poster != nil {
			poster := set(*v.Poster)
			v.Poster = &poster
		}
		c.Video = &v
	case m.Audio != nil:
		a := *m.Audio
		a.ProposedAsset = set(a.ProposedAsset)
		c.Audio = &a
	case m.Interactive != nil:
		it := *m.Interactive
		it.ProposedAsset = set(it.ProposedAsset)
		c.Interactive = &it
	}
	return &c
}

func cloneAll[T any](in []*T) []*T {
	if in == nil {
		return nil
	}
	out := make([]*T, len(in))
	for i, x := range in {
		c := *x
		out[i] = &c
	}
	return out
}

func validateChecks(checks []*Check) error {
	seen := map[string]bool{}
	for _, ch := range checks {
		if ch == nil || ch.ID == "" || seen[ch.ID] || strings.TrimSpace(ch.Prompt) == "" || strings.TrimSpace(ch.Answer) == "" {
			id := ""
			if ch != nil {
				id = ch.ID
			}
			return fmt.Errorf("check %q needs a unique id, a prompt and an answer", id)
		}
		seen[ch.ID] = true
	}
	return nil
}

func (m *ProposedMedia) validate() error {
	if m == nil {
		return errors.New("missing")
	}
	set := 0
	for _, isSet := range []bool{m.Text != "", m.Image != nil, m.Video != nil, m.Audio != nil, m.Interactive != nil, m.Diagram != nil} {
		if isSet {
			set++
		}
	}
	if set != 1 {
		return fmt.Errorf("exactly one of text, image, video, audio, interactive or diagram must be set, found %d", set)
	}
	switch {
	case m.Image != nil:
		return firstError(m.Image.validate(), required("alt text", m.Image.Alt), required("credit", m.Image.Credit))
	case m.Video != nil:
		var poster error
		if m.Video.Poster != nil {
			poster = m.Video.Poster.validate()
		}
		return firstError(m.Video.validate(), poster, required("transcript", m.Video.Transcript), required("credit", m.Video.Credit))
	case m.Audio != nil:
		return firstError(m.Audio.validate(), required("transcript", m.Audio.Transcript), required("credit", m.Audio.Credit))
	case m.Interactive != nil:
		return firstError(m.Interactive.validate(), required("description", m.Interactive.Description))
	case m.Diagram != nil && (m.Diagram.Syntax == "" || m.Diagram.Source == "" || m.Diagram.Alt == ""):
		return errors.New("a diagram needs syntax, source and alt text")
	}
	return nil
}

func required(what, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s is required", what)
	}
	return nil
}

func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func (n NodeRef) validate(known map[NodeKind]map[string]bool) error {
	keys, ok := known[n.Kind]
	switch {
	case !ok:
		return fmt.Errorf("unknown node kind %q", n.Kind)
	case (n.Key == "") == (n.ExistingID == ""):
		return fmt.Errorf("%s: set either key or existing_id", n.Kind)
	case n.Key != "" && !keys[n.Key]:
		return fmt.Errorf("unknown %s %q", n.Kind, n.Key)
	}
	return nil
}
