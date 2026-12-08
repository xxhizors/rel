// Package service holds Research's use cases. ApplyService turns accepted
// proposal items into Knowledge drafts through Knowledge's public API. It
// never submits or approves: AI output only ever becomes drafts, and people
// verify them through the normal review flow.
package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	kpb "rel/contracts/gen/go/rel/knowledge/v1"
	"rel/research/domain"
)

// BaseKnowledgeWriter is the part of Knowledge's API Research writes
// through. The generated KnowledgeServiceClient satisfies it. Calls must carry
// the creator's identity (x-user-id) in the context: drafts belong to the
// creator who accepted them, not to Research.
type BaseKnowledgeWriter interface {
	CreateTag(ctx context.Context, in *kpb.CreateTagRequest, opts ...grpc.CallOption) (*kpb.CreateTagResponse, error)
	CreateCardDraft(ctx context.Context, in *kpb.CreateCardDraftRequest, opts ...grpc.CallOption) (*kpb.CreateCardDraftResponse, error)
	UpdateCardDraft(ctx context.Context, in *kpb.UpdateCardDraftRequest, opts ...grpc.CallOption) (*kpb.UpdateCardDraftResponse, error)
	GetCard(ctx context.Context, in *kpb.GetCardRequest, opts ...grpc.CallOption) (*kpb.GetCardResponse, error)
	CreateDeckDraft(ctx context.Context, in *kpb.CreateDeckDraftRequest, opts ...grpc.CallOption) (*kpb.CreateDeckDraftResponse, error)
	GetDeck(ctx context.Context, in *kpb.GetDeckRequest, opts ...grpc.CallOption) (*kpb.GetDeckResponse, error)
	UpdateDeckDraft(ctx context.Context, in *kpb.UpdateDeckDraftRequest, opts ...grpc.CallOption) (*kpb.UpdateDeckDraftResponse, error)
	AddRelation(ctx context.Context, in *kpb.AddRelationRequest, opts ...grpc.CallOption) (*kpb.AddRelationResponse, error)
	CreateTrackDraft(ctx context.Context, in *kpb.CreateTrackDraftRequest, opts ...grpc.CallOption) (*kpb.CreateTrackDraftResponse, error)
	UpdateTrackDraft(ctx context.Context, in *kpb.UpdateTrackDraftRequest, opts ...grpc.CallOption) (*kpb.UpdateTrackDraftResponse, error)
}

type ApplyService struct {
	knowledge BaseKnowledgeWriter
}

func NewApplyService(knowledge BaseKnowledgeWriter) *ApplyService {
	return &ApplyService{knowledge: knowledge}
}

// Apply writes every accepted or edited item that is not yet in Knowledge as
// a draft, in dependency order: tags, cards, decks, relations, tracks. Items
// already in Knowledge and marked edited (cards, decks, tracks) get a new
// draft version with the proposal's content. It returns a copy of the
// proposal with each new item's Knowledge id. On error the returned copy
// holds what was applied so far, so a retry continues instead of
// duplicating.
func (s *ApplyService) Apply(ctx context.Context, p *domain.Proposal) (*domain.Proposal, error) {
	if err := p.ValidateApply(); err != nil {
		return nil, fmt.Errorf("proposal %s is not ready to apply: %w", p.ID, err)
	}
	out := p.Clone()
	a := &applier{s: s, p: out, sources: map[string]*domain.Source{}, cardRefs: map[string]*kpb.CardRef{}}
	for _, src := range out.Sources {
		a.sources[src.ID] = src
	}
	for _, step := range []func(context.Context) error{a.tags, a.cards, a.decks, a.relations, a.tracks} {
		if err := step(ctx); err != nil {
			return out, err
		}
	}
	return out, nil
}

type applier struct {
	s        *ApplyService
	p        *domain.Proposal
	sources  map[string]*domain.Source
	cardRefs map[string]*kpb.CardRef // card key -> pinned version for decks
}

func (a *applier) generation() *kpb.Generation {
	return &kpb.Generation{Auto: true, Metadata: map[string]string{
		"model": a.p.Model, "relify_spec": a.p.SpecVersion, "proposal": a.p.ID,
	}}
}

func (a *applier) tags(ctx context.Context) error {
	for _, t := range a.p.Tags {
		if !t.Status.Applies() {
			continue
		}
		_, err := a.s.knowledge.CreateTag(ctx, &kpb.CreateTagRequest{Tag: &kpb.Tag{Slug: t.Slug, Name: t.Name}})
		if err != nil && status.Code(err) != codes.AlreadyExists {
			return fmt.Errorf("tag %s: %w", t.Slug, err)
		}
	}
	return nil
}

func (a *applier) cards(ctx context.Context) error {
	for _, c := range a.p.Cards {
		edited := c.KnowledgeID != "" && c.Status == domain.ItemEdited
		if c.KnowledgeID != "" && !edited {
			ref, err := a.latestCardRef(ctx, c.KnowledgeID)
			if err != nil {
				return fmt.Errorf("card %s: %w", c.Key, err)
			}
			a.cardRefs[c.Key] = ref
			continue
		}
		if !c.Status.Applies() {
			continue
		}
		// Translated first, so a file not yet uploaded stops before any draft exists.
		items, err := mediaItems(c.Items)
		if err != nil {
			return fmt.Errorf("card %s: %w", c.Key, err)
		}
		id := c.KnowledgeID
		if id == "" {
			created, err := a.s.knowledge.CreateCardDraft(ctx, &kpb.CreateCardDraftRequest{})
			if err != nil {
				return fmt.Errorf("card %s: %w", c.Key, err)
			}
			id = created.GetCard().GetId()
		}
		// On a published card this starts a new draft version.
		updated, err := a.s.knowledge.UpdateCardDraft(ctx, &kpb.UpdateCardDraftRequest{
			CardId:     id,
			MediaItems: items,
			Tags:       c.Tags,
			Provenance: &kpb.Provenance{Citations: a.citations(c.Citations), Generation: a.generation()},
			Checks:     checks(c.Checks),
			Narration:  strings.TrimSpace(c.Spoken),
		})
		if err != nil {
			return fmt.Errorf("card %s (%s): %w", c.Key, id, err)
		}
		c.KnowledgeID = id
		a.cardRefs[c.Key] = &kpb.CardRef{CardId: id, Version: updated.GetVersion().GetVersion()}
	}
	return nil
}

func (a *applier) latestCardRef(ctx context.Context, id string) (*kpb.CardRef, error) {
	res, err := a.s.knowledge.GetCard(ctx, &kpb.GetCardRequest{CardId: id})
	if err != nil {
		return nil, err
	}
	versions := res.GetVersions()
	if len(versions) == 0 {
		return nil, fmt.Errorf("card %s has no versions", id)
	}
	return &kpb.CardRef{CardId: id, Version: versions[len(versions)-1].GetVersion()}, nil
}

func (a *applier) decks(ctx context.Context) error {
	for _, d := range a.p.Decks {
		edited := d.KnowledgeID != "" && d.Status == domain.ItemEdited
		if (d.KnowledgeID != "" && !edited) || !d.Status.Applies() {
			continue
		}
		id, cover := d.KnowledgeID, ""
		if edited {
			// Keep what the proposal does not describe, such as the cover.
			current, err := a.s.knowledge.GetDeck(ctx, &kpb.GetDeckRequest{DeckId: id})
			if err != nil {
				return fmt.Errorf("deck %s (%s): %w", d.Key, id, err)
			}
			if vs := current.GetVersions(); len(vs) > 0 {
				cover = vs[len(vs)-1].GetCoverAssetId()
			}
		} else {
			created, err := a.s.knowledge.CreateDeckDraft(ctx, &kpb.CreateDeckDraftRequest{})
			if err != nil {
				return fmt.Errorf("deck %s: %w", d.Key, err)
			}
			id = created.GetDeck().GetId()
		}
		refs := make([]*kpb.CardRef, len(d.Cards))
		for i, k := range d.Cards {
			refs[i] = a.cardRefs[k]
		}
		_, err := a.s.knowledge.UpdateDeckDraft(ctx, &kpb.UpdateDeckDraftRequest{
			DeckId: id, Title: d.Title, Cards: refs, Tags: d.Tags, Checks: checks(d.Checks), Generation: a.generation(),
			CoverAssetId: cover,
		})
		if err != nil {
			return fmt.Errorf("deck %s (%s): %w", d.Key, id, err)
		}
		d.KnowledgeID = id
	}
	return nil
}

var relationTypes = map[string]kpb.RelationType{
	"requires":    kpb.RelationType_RELATION_TYPE_REQUIRES,
	"follows":     kpb.RelationType_RELATION_TYPE_FOLLOWS,
	"updates":     kpb.RelationType_RELATION_TYPE_UPDATES,
	"contradicts": kpb.RelationType_RELATION_TYPE_CONTRADICTS,
	"see_also":    kpb.RelationType_RELATION_TYPE_SEE_ALSO,
}

func (a *applier) relations(ctx context.Context) error {
	for _, r := range a.p.Relations {
		if r.KnowledgeID != "" || !r.Status.Applies() {
			continue
		}
		t, ok := relationTypes[r.Type]
		if !ok {
			return fmt.Errorf("relation %s: unknown type %q", r.Key, r.Type)
		}
		from, err := a.node(r.From)
		if err != nil {
			return fmt.Errorf("relation %s: %w", r.Key, err)
		}
		to, err := a.node(r.To)
		if err != nil {
			return fmt.Errorf("relation %s: %w", r.Key, err)
		}
		res, err := a.s.knowledge.AddRelation(ctx, &kpb.AddRelationRequest{From: from, To: to, Type: t})
		if err != nil {
			return fmt.Errorf("relation %s: %w", r.Key, err)
		}
		r.KnowledgeID = res.GetRelation().GetId()
	}
	return nil
}

func (a *applier) node(n domain.NodeRef) (*kpb.NodeRef, error) {
	kind := kpb.NodeKind_NODE_KIND_CARD
	if n.Kind == domain.NodeDeck {
		kind = kpb.NodeKind_NODE_KIND_DECK
	}
	if n.ExistingID != "" {
		return &kpb.NodeRef{Kind: kind, Id: n.ExistingID}, nil
	}
	id := a.knowledgeID(n)
	if id == "" {
		return nil, fmt.Errorf("%s is not in Knowledge yet", n)
	}
	return &kpb.NodeRef{Kind: kind, Id: id}, nil
}

func (a *applier) knowledgeID(n domain.NodeRef) string {
	if n.Kind == domain.NodeDeck {
		for _, d := range a.p.Decks {
			if d.Key == n.Key {
				return d.KnowledgeID
			}
		}
		return ""
	}
	for _, c := range a.p.Cards {
		if c.Key == n.Key {
			return c.KnowledgeID
		}
	}
	return ""
}

// tracks creates accepted tracks, nested tracks first so their ids exist when
// the tracks containing them are written. An applied track marked edited gets
// a new draft version with its new title and steps.
func (a *applier) tracks(ctx context.Context) error {
	for _, t := range a.p.TracksInDependencyOrder() {
		update := t.KnowledgeID != "" && t.Status == domain.ItemEdited
		if (t.KnowledgeID != "" && !update) || !t.Status.Applies() {
			continue
		}
		id := t.KnowledgeID
		if id == "" {
			created, err := a.s.knowledge.CreateTrackDraft(ctx, &kpb.CreateTrackDraftRequest{})
			if err != nil {
				return fmt.Errorf("track %s: %w", t.Key, err)
			}
			id = created.GetTrack().GetId()
		}
		steps, err := a.steps(t)
		if err != nil {
			return err
		}
		if _, err := a.s.knowledge.UpdateTrackDraft(ctx, &kpb.UpdateTrackDraftRequest{TrackId: id, Title: t.Title, Steps: steps}); err != nil {
			return fmt.Errorf("track %s (%s): %w", t.Key, id, err)
		}
		t.KnowledgeID = id
	}
	return nil
}

func (a *applier) steps(t *domain.ProposedTrack) ([]*kpb.TrackStep, error) {
	out := make([]*kpb.TrackStep, len(t.Steps))
	for i, st := range t.Steps {
		switch {
		case st.ExistingDeck != "":
			out[i] = &kpb.TrackStep{Kind: kpb.TrackStepKind_TRACK_STEP_KIND_DECK, Id: st.ExistingDeck}
			continue
		case st.ExistingTrack != "":
			out[i] = &kpb.TrackStep{Kind: kpb.TrackStepKind_TRACK_STEP_KIND_TRACK, Id: st.ExistingTrack}
			continue
		}
		if st.Deck != "" {
			id := a.knowledgeID(domain.NodeRef{Kind: domain.NodeDeck, Key: st.Deck})
			if id == "" {
				return nil, fmt.Errorf("track %s: deck %s is not in Knowledge yet", t.Key, st.Deck)
			}
			out[i] = &kpb.TrackStep{Kind: kpb.TrackStepKind_TRACK_STEP_KIND_DECK, Id: id}
			continue
		}
		var id string
		for _, x := range a.p.Tracks {
			if x.Key == st.Track {
				id = x.KnowledgeID
			}
		}
		if id == "" {
			return nil, fmt.Errorf("track %s: track %s is not in Knowledge yet", t.Key, st.Track)
		}
		out[i] = &kpb.TrackStep{Kind: kpb.TrackStepKind_TRACK_STEP_KIND_TRACK, Id: id}
	}
	return out, nil
}

// citations copies the source's title and URL into each citation, so readers
// see them without calling Research.
func (a *applier) citations(cs []*domain.Citation) []*kpb.Citation {
	out := make([]*kpb.Citation, len(cs))
	for i, c := range cs {
		src := a.sources[c.SourceID]
		url := c.URL
		if url == "" && src.Kind == domain.SourceURL {
			url = src.URI
		}
		out[i] = &kpb.Citation{SourceId: c.SourceID, SourceTitle: src.Title, SourceUrl: url, Locator: c.Locator, Excerpt: c.Excerpt}
	}
	return out
}

func checks(cs []*domain.Check) []*kpb.Check {
	out := make([]*kpb.Check, len(cs))
	for i, ch := range cs {
		out[i] = &kpb.Check{Id: ch.ID, Prompt: ch.Prompt, Answer: ch.Answer}
	}
	return out
}

// ErrAssetNotUploaded is returned when a proposed item's file has not been
// uploaded to Knowledge yet (relify uploads files before applying).
var ErrAssetNotUploaded = errors.New("file not uploaded to Knowledge yet")

// mediaItems translates a proposed card's items into Knowledge's, in order.
func mediaItems(items []*domain.ProposedMedia) ([]*kpb.MediaItem, error) {
	out := make([]*kpb.MediaItem, len(items))
	for i, m := range items {
		for _, asset := range m.Assets() {
			if !asset.Uploaded() {
				return nil, fmt.Errorf("item %d (%s): %w", i+1, asset.File, ErrAssetNotUploaded)
			}
		}
		item := &kpb.MediaItem{Id: fmt.Sprintf("m%d", i+1)}
		switch {
		case m.Image != nil:
			item.Type = kpb.MediaType_MEDIA_TYPE_IMAGE
			item.Content = &kpb.MediaItem_Image{Image: &kpb.ImageContent{
				AssetId: m.Image.AssetID, Alt: m.Image.Alt, Caption: m.Image.Caption, Credit: m.Image.Credit,
			}}
		case m.Video != nil:
			item.Type = kpb.MediaType_MEDIA_TYPE_VIDEO
			video := &kpb.VideoContent{AssetId: m.Video.AssetID, Transcript: m.Video.Transcript, Caption: m.Video.Caption, Credit: m.Video.Credit}
			if m.Video.Poster != nil {
				video.PosterAssetId = m.Video.Poster.AssetID
			}
			item.Content = &kpb.MediaItem_Video{Video: video}
		case m.Audio != nil:
			item.Type = kpb.MediaType_MEDIA_TYPE_AUDIO
			item.Content = &kpb.MediaItem_Audio{Audio: &kpb.AudioContent{AssetId: m.Audio.AssetID, Transcript: m.Audio.Transcript, Credit: m.Audio.Credit}}
		case m.Interactive != nil:
			item.Type = kpb.MediaType_MEDIA_TYPE_INTERACTIVE
			item.Content = &kpb.MediaItem_Interactive{Interactive: &kpb.InteractiveContent{AssetId: m.Interactive.AssetID, Description: m.Interactive.Description}}
		case m.Diagram != nil:
			item.Type = kpb.MediaType_MEDIA_TYPE_DIAGRAM
			item.Content = &kpb.MediaItem_Diagram{Diagram: &kpb.DiagramContent{
				Syntax: diagramSyntax(m.Diagram.Syntax), Source: m.Diagram.Source, Alt: m.Diagram.Alt, Caption: m.Diagram.Caption,
			}}
		default:
			item.Type = kpb.MediaType_MEDIA_TYPE_TEXT
			item.Content = &kpb.MediaItem_Text{Text: &kpb.TextContent{Markdown: m.Text}}
		}
		out[i] = item
	}
	return out, nil
}

func diagramSyntax(s string) kpb.DiagramSyntax {
	if s == "mermaid" {
		return kpb.DiagramSyntax_DIAGRAM_SYNTAX_MERMAID
	}
	return kpb.DiagramSyntax_DIAGRAM_SYNTAX_UNSPECIFIED // Knowledge refuses it
}
