package handler

import (
	pb "rel/contracts/gen/go/rel/knowledge/v1"
	"rel/knowledge/domain"
	"rel/knowledge/service"
)

// Mappers convert between proto messages and domain types. They hold no
// rules: unknown enum values map to the zero value, and the domain or service
// rejects them.

// ---------------------------------------------------------------------------
// Enums
// ---------------------------------------------------------------------------

var statusToPB = map[domain.VersionStatus]pb.VersionStatus{
	domain.StatusDraft:     pb.VersionStatus_VERSION_STATUS_DRAFT,
	domain.StatusInReview:  pb.VersionStatus_VERSION_STATUS_IN_REVIEW,
	domain.StatusPublished: pb.VersionStatus_VERSION_STATUS_PUBLISHED,
}

var mediaTypeToPB = map[domain.MediaType]pb.MediaType{
	domain.MediaText:        pb.MediaType_MEDIA_TYPE_TEXT,
	domain.MediaImage:       pb.MediaType_MEDIA_TYPE_IMAGE,
	domain.MediaVideo:       pb.MediaType_MEDIA_TYPE_VIDEO,
	domain.MediaAudio:       pb.MediaType_MEDIA_TYPE_AUDIO,
	domain.MediaInteractive: pb.MediaType_MEDIA_TYPE_INTERACTIVE,
	domain.MediaDiagram:     pb.MediaType_MEDIA_TYPE_DIAGRAM,
}

var diagramSyntaxToPB = map[domain.DiagramSyntax]pb.DiagramSyntax{
	domain.DiagramMermaid: pb.DiagramSyntax_DIAGRAM_SYNTAX_MERMAID,
}

var nodeKindToPB = map[domain.NodeKind]pb.NodeKind{
	domain.NodeCard: pb.NodeKind_NODE_KIND_CARD,
	domain.NodeDeck: pb.NodeKind_NODE_KIND_DECK,
}

var relationTypeToPB = map[domain.RelationType]pb.RelationType{
	domain.RelationRequires:    pb.RelationType_RELATION_TYPE_REQUIRES,
	domain.RelationSeeAlso:     pb.RelationType_RELATION_TYPE_SEE_ALSO,
	domain.RelationFollows:     pb.RelationType_RELATION_TYPE_FOLLOWS,
	domain.RelationUpdates:     pb.RelationType_RELATION_TYPE_UPDATES,
	domain.RelationContradicts: pb.RelationType_RELATION_TYPE_CONTRADICTS,
}

var subjectKindToPB = map[domain.SubjectKind]pb.SubjectKind{
	domain.SubjectCard:  pb.SubjectKind_SUBJECT_KIND_CARD,
	domain.SubjectDeck:  pb.SubjectKind_SUBJECT_KIND_DECK,
	domain.SubjectTrack: pb.SubjectKind_SUBJECT_KIND_TRACK,
}

var outcomeFromPB = map[pb.DecisionOutcome]service.DecisionOutcome{
	pb.DecisionOutcome_DECISION_OUTCOME_APPROVE: service.OutcomeApprove,
	pb.DecisionOutcome_DECISION_OUTCOME_REJECT:  service.OutcomeReject,
}

// reverse builds the inverse of a one-to-one map.
func reverse[K comparable, V comparable](m map[K]V) map[V]K {
	out := make(map[V]K, len(m))
	for k, v := range m {
		out[v] = k
	}
	return out
}

var (
	statusFromPB        = reverse(statusToPB)
	mediaTypeFromPB     = reverse(mediaTypeToPB)
	diagramSyntaxFromPB = reverse(diagramSyntaxToPB)
	nodeKindFromPB      = reverse(nodeKindToPB)
	relationTypeFromPB  = reverse(relationTypeToPB)
	subjectKindFromPB   = reverse(subjectKindToPB)
)

// ---------------------------------------------------------------------------
// Domain → proto
// ---------------------------------------------------------------------------

func tagToPB(t *domain.Tag) *pb.Tag {
	if t == nil {
		return nil
	}
	return &pb.Tag{Slug: t.Slug, Name: t.Name}
}

func tagsToPB(tags []*domain.Tag) []*pb.Tag {
	out := make([]*pb.Tag, len(tags))
	for i, t := range tags {
		out[i] = tagToPB(t)
	}
	return out
}

func mediaItemsToPB(items []*domain.MediaItem) []*pb.MediaItem {
	out := make([]*pb.MediaItem, 0, len(items))
	for _, m := range items {
		if m == nil {
			continue
		}
		item := &pb.MediaItem{Id: m.ID, Type: mediaTypeToPB[m.Type]}
		switch {
		case m.Text != nil:
			item.Content = &pb.MediaItem_Text{Text: &pb.TextContent{Markdown: m.Text.Markdown}}
		case m.Image != nil:
			item.Content = &pb.MediaItem_Image{Image: &pb.ImageContent{AssetId: m.Image.AssetID, Alt: m.Image.Alt, Caption: m.Image.Caption, Credit: m.Image.Credit}}
		case m.Video != nil:
			item.Content = &pb.MediaItem_Video{Video: &pb.VideoContent{
				AssetId: m.Video.AssetID, Transcript: m.Video.Transcript, Caption: m.Video.Caption,
				PosterAssetId: m.Video.PosterAssetID, DurationSeconds: int32(m.Video.DurationSeconds), Credit: m.Video.Credit,
			}}
		case m.Audio != nil:
			item.Content = &pb.MediaItem_Audio{Audio: &pb.AudioContent{AssetId: m.Audio.AssetID, Transcript: m.Audio.Transcript, DurationSeconds: int32(m.Audio.DurationSeconds), Credit: m.Audio.Credit}}
		case m.Interactive != nil:
			item.Content = &pb.MediaItem_Interactive{Interactive: &pb.InteractiveContent{AssetId: m.Interactive.AssetID, Description: m.Interactive.Description}}
		case m.Diagram != nil:
			item.Content = &pb.MediaItem_Diagram{Diagram: &pb.DiagramContent{
				Syntax: diagramSyntaxToPB[m.Diagram.Syntax], Source: m.Diagram.Source, Alt: m.Diagram.Alt, Caption: m.Diagram.Caption,
			}}
		}
		out = append(out, item)
	}
	return out
}

func generationToPB(g *domain.Generation) *pb.Generation {
	if g == nil {
		return nil
	}
	return &pb.Generation{Auto: g.Auto, Metadata: g.Metadata}
}

func provenanceToPB(p *domain.Provenance) *pb.Provenance {
	if p == nil {
		return nil
	}
	citations := make([]*pb.Citation, 0, len(p.Citations))
	for _, c := range p.Citations {
		if c == nil {
			continue
		}
		citations = append(citations, &pb.Citation{SourceId: c.SourceID, SourceTitle: c.SourceTitle, SourceUrl: c.SourceURL, Locator: c.Locator, Excerpt: c.Excerpt})
	}
	return &pb.Provenance{Citations: citations, Generation: generationToPB(p.Generation)}
}

func cardToPB(c *domain.Card) *pb.Card {
	if c == nil {
		return nil
	}
	return &pb.Card{Id: c.ID, AuthorId: c.AuthorID, CreatedAt: c.CreatedAt}
}

func cardVersionToPB(v *domain.CardVersion) *pb.CardVersion {
	if v == nil {
		return nil
	}
	return &pb.CardVersion{
		CardId: v.CardID, Version: int32(v.Version), Status: statusToPB[v.Status], ContentHash: v.ContentHash,
		MediaItems: mediaItemsToPB(v.MediaItems), Tags: v.Tags, Provenance: provenanceToPB(v.Provenance),
		TimeOverrideSeconds: int32(v.TimeOverrideSeconds),
		Checks:              checksToPB(v.Checks),
		Narration:           v.Narration,
		CreatedBy:           v.CreatedBy, CreatedAt: v.CreatedAt, PublishedAt: v.PublishedAt,
	}
}

func cardVersionsToPB(vs []*domain.CardVersion) []*pb.CardVersion {
	out := make([]*pb.CardVersion, len(vs))
	for i, v := range vs {
		out[i] = cardVersionToPB(v)
	}
	return out
}

func cardRefsToPB(refs []domain.CardRef) []*pb.CardRef {
	out := make([]*pb.CardRef, len(refs))
	for i, r := range refs {
		out[i] = &pb.CardRef{CardId: r.CardID, Version: int32(r.Version)}
	}
	return out
}

func checksToPB(checks []*domain.Check) []*pb.Check {
	out := make([]*pb.Check, 0, len(checks))
	for _, c := range checks {
		if c == nil {
			continue
		}
		out = append(out, &pb.Check{Id: c.ID, Prompt: c.Prompt, Answer: c.Answer})
	}
	return out
}

func deckToPB(d *domain.Deck) *pb.Deck {
	if d == nil {
		return nil
	}
	return &pb.Deck{Id: d.ID, AuthorId: d.AuthorID, CreatedAt: d.CreatedAt}
}

func deckVersionToPB(v *domain.DeckVersion) *pb.DeckVersion {
	if v == nil {
		return nil
	}
	return &pb.DeckVersion{
		DeckId: v.DeckID, Version: int32(v.Version), Status: statusToPB[v.Status], ContentHash: v.ContentHash,
		Title: v.Title, Cards: cardRefsToPB(v.Cards), Tags: v.Tags, Checks: checksToPB(v.Checks),
		Generation: generationToPB(v.Generation), CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt, PublishedAt: v.PublishedAt,
		CoverAssetId: v.CoverAssetID,
	}
}

func deckVersionsToPB(vs []*domain.DeckVersion) []*pb.DeckVersion {
	out := make([]*pb.DeckVersion, len(vs))
	for i, v := range vs {
		out[i] = deckVersionToPB(v)
	}
	return out
}

func deckSummaryToPB(s *service.PublishedDeckSummary) *pb.PublishedDeckSummary {
	v := s.Deck
	return &pb.PublishedDeckSummary{
		DeckId: v.DeckID, Version: int32(v.Version), Title: v.Title, Tags: v.Tags,
		Stats: deckStatsToPB(s.Stats), CoverAssetId: v.CoverAssetID,
	}
}

func deckStatsToPB(s service.DeckStats) *pb.DeckStats {
	return &pb.DeckStats{CardCount: int32(s.CardCount), EstimatedMinutes: int32(s.EstimatedMinutes)}
}

func deckSummariesToPB(vs []*service.PublishedDeckSummary) []*pb.PublishedDeckSummary {
	out := make([]*pb.PublishedDeckSummary, len(vs))
	for i, v := range vs {
		out[i] = deckSummaryToPB(v)
	}
	return out
}

func trackToPB(t *domain.Track) *pb.Track {
	if t == nil {
		return nil
	}
	return &pb.Track{Id: t.ID, AuthorId: t.AuthorID, CreatedAt: t.CreatedAt}
}

func trackVersionToPB(v *domain.TrackVersion) *pb.TrackVersion {
	if v == nil {
		return nil
	}
	return &pb.TrackVersion{
		TrackId: v.TrackID, Version: int32(v.Version), Status: statusToPB[v.Status], ContentHash: v.ContentHash,
		Title: v.Title, Steps: trackStepsToPB(v.Steps), CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt, PublishedAt: v.PublishedAt,
	}
}

var stepKindToPB = map[domain.StepKind]pb.TrackStepKind{
	domain.StepDeck:  pb.TrackStepKind_TRACK_STEP_KIND_DECK,
	domain.StepTrack: pb.TrackStepKind_TRACK_STEP_KIND_TRACK,
}

func trackStepsToPB(steps []domain.TrackStep) []*pb.TrackStep {
	out := make([]*pb.TrackStep, len(steps))
	for i, s := range steps {
		out[i] = &pb.TrackStep{Kind: stepKindToPB[s.Kind], Id: s.ID}
	}
	return out
}

// trackStepsFromPB maps steps; an unknown kind becomes an empty kind, which
// the domain refuses.
func trackStepsFromPB(steps []*pb.TrackStep) []domain.TrackStep {
	out := make([]domain.TrackStep, len(steps))
	for i, s := range steps {
		var kind domain.StepKind
		for k, v := range stepKindToPB {
			if v == s.GetKind() {
				kind = k
			}
		}
		out[i] = domain.TrackStep{Kind: kind, ID: s.GetId()}
	}
	return out
}

func trackStatsToPB(s service.TrackStats) *pb.TrackStats {
	return &pb.TrackStats{DeckCount: int32(s.DeckCount), EstimatedMinutes: int32(s.EstimatedMinutes)}
}

func trackSummaryToPB(t *service.PublishedTrackSummary) *pb.PublishedTrackSummary {
	return &pb.PublishedTrackSummary{Track: trackVersionToPB(t.Track), Stats: trackStatsToPB(t.Stats)}
}

func publishedTrackStepsToPB(steps []*service.PublishedTrackStep) []*pb.PublishedTrackStep {
	out := make([]*pb.PublishedTrackStep, 0, len(steps))
	for _, s := range steps {
		switch {
		case s.Deck != nil:
			out = append(out, &pb.PublishedTrackStep{Item: &pb.PublishedTrackStep_Deck{Deck: deckSummaryToPB(s.Deck)}})
		case s.Track != nil:
			out = append(out, &pb.PublishedTrackStep{Item: &pb.PublishedTrackStep_Track{Track: trackSummaryToPB(s.Track)}})
		}
	}
	return out
}

func trackVersionsToPB(vs []*domain.TrackVersion) []*pb.TrackVersion {
	out := make([]*pb.TrackVersion, len(vs))
	for i, v := range vs {
		out[i] = trackVersionToPB(v)
	}
	return out
}

func nodeToPB(n domain.NodeRef) *pb.NodeRef {
	return &pb.NodeRef{Kind: nodeKindToPB[n.Kind], Id: n.ID}
}

func relationToPB(r *domain.Relation) *pb.Relation {
	if r == nil {
		return nil
	}
	return &pb.Relation{
		Id: r.ID, From: nodeToPB(r.From), To: nodeToPB(r.To), Type: relationTypeToPB[r.Type], Data: r.Data,
		Status: statusToPB[r.Status], CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt,
	}
}

func assetToPB(a *domain.MediaAsset) *pb.MediaAsset {
	if a == nil {
		return nil
	}
	return &pb.MediaAsset{Id: a.ID, Type: mediaTypeToPB[a.Type], MimeType: a.MimeType, SizeBytes: a.SizeBytes, Sha256: a.SHA256, UploadedBy: a.UploadedBy, CreatedAt: a.CreatedAt}
}

func versionRefsToPB(refs []domain.VersionRef) []*pb.VersionRef {
	out := make([]*pb.VersionRef, len(refs))
	for i, r := range refs {
		out[i] = &pb.VersionRef{Kind: subjectKindToPB[r.Kind], Id: r.ID, Version: int32(r.Version)}
	}
	return out
}

func closureGapsToPB(gaps []service.ClosureGap) []*pb.ClosureGap {
	out := make([]*pb.ClosureGap, len(gaps))
	for i, g := range gaps {
		out[i] = &pb.ClosureGap{CardId: g.CardID, MissingCardId: g.MissingCardID}
	}
	return out
}

// ---------------------------------------------------------------------------
// Proto → domain
// ---------------------------------------------------------------------------

// mediaItemsFromPB maps whichever template is set; the domain then checks it
// matches the declared type.
func mediaItemsFromPB(items []*pb.MediaItem) []*domain.MediaItem {
	out := make([]*domain.MediaItem, 0, len(items))
	for _, m := range items {
		if m == nil {
			continue
		}
		item := &domain.MediaItem{ID: m.GetId(), Type: mediaTypeFromPB[m.GetType()]}
		switch c := m.GetContent().(type) {
		case *pb.MediaItem_Text:
			item.Text = &domain.TextContent{Markdown: c.Text.GetMarkdown()}
		case *pb.MediaItem_Image:
			item.Image = &domain.ImageContent{AssetID: c.Image.GetAssetId(), Alt: c.Image.GetAlt(), Caption: c.Image.GetCaption(), Credit: c.Image.GetCredit()}
		case *pb.MediaItem_Video:
			item.Video = &domain.VideoContent{
				AssetID: c.Video.GetAssetId(), Transcript: c.Video.GetTranscript(), Caption: c.Video.GetCaption(),
				PosterAssetID: c.Video.GetPosterAssetId(), DurationSeconds: int(c.Video.GetDurationSeconds()), Credit: c.Video.GetCredit(),
			}
		case *pb.MediaItem_Audio:
			item.Audio = &domain.AudioContent{AssetID: c.Audio.GetAssetId(), Transcript: c.Audio.GetTranscript(), DurationSeconds: int(c.Audio.GetDurationSeconds()), Credit: c.Audio.GetCredit()}
		case *pb.MediaItem_Interactive:
			item.Interactive = &domain.InteractiveContent{AssetID: c.Interactive.GetAssetId(), Description: c.Interactive.GetDescription()}
		case *pb.MediaItem_Diagram:
			item.Diagram = &domain.DiagramContent{
				Syntax: diagramSyntaxFromPB[c.Diagram.GetSyntax()], Source: c.Diagram.GetSource(), Alt: c.Diagram.GetAlt(), Caption: c.Diagram.GetCaption(),
			}
		}
		out = append(out, item)
	}
	return out
}

func generationFromPB(g *pb.Generation) *domain.Generation {
	if g == nil {
		return nil
	}
	return &domain.Generation{Auto: g.GetAuto(), Metadata: g.GetMetadata()}
}

func provenanceFromPB(p *pb.Provenance) *domain.Provenance {
	if p == nil {
		return nil
	}
	citations := make([]*domain.Citation, 0, len(p.GetCitations()))
	for _, c := range p.GetCitations() {
		if c == nil {
			continue
		}
		citations = append(citations, &domain.Citation{SourceID: c.GetSourceId(), SourceTitle: c.GetSourceTitle(), SourceURL: c.GetSourceUrl(), Locator: c.GetLocator(), Excerpt: c.GetExcerpt()})
	}
	return &domain.Provenance{Citations: citations, Generation: generationFromPB(p.GetGeneration())}
}

func cardRefsFromPB(refs []*pb.CardRef) []domain.CardRef {
	out := make([]domain.CardRef, 0, len(refs))
	for _, r := range refs {
		if r == nil {
			continue
		}
		out = append(out, domain.CardRef{CardID: r.GetCardId(), Version: int(r.GetVersion())})
	}
	return out
}

func checksFromPB(checks []*pb.Check) []*domain.Check {
	out := make([]*domain.Check, 0, len(checks))
	for _, c := range checks {
		if c == nil {
			continue
		}
		out = append(out, &domain.Check{ID: c.GetId(), Prompt: c.GetPrompt(), Answer: c.GetAnswer()})
	}
	return out
}

func nodeFromPB(n *pb.NodeRef) domain.NodeRef {
	if n == nil {
		return domain.NodeRef{}
	}
	return domain.NodeRef{Kind: nodeKindFromPB[n.GetKind()], ID: n.GetId()}
}

func versionRefsFromPB(refs []*pb.VersionRef) []domain.VersionRef {
	out := make([]domain.VersionRef, 0, len(refs))
	for _, r := range refs {
		if r == nil {
			continue
		}
		out = append(out, domain.VersionRef{Kind: subjectKindFromPB[r.GetKind()], ID: r.GetId(), Version: int(r.GetVersion())})
	}
	return out
}

func cardAudioToPB(a *domain.CardAudio) *pb.CardAudio {
	if a == nil {
		return nil
	}
	return &pb.CardAudio{CardId: a.CardID, Version: int32(a.Version), Voice: a.Voice, AssetId: a.AssetID, DurationMs: a.DurationMs, CreatedAt: a.CreatedAt}
}

func cardAudiosToPB(as []*domain.CardAudio) []*pb.CardAudio {
	out := make([]*pb.CardAudio, len(as))
	for i, a := range as {
		out[i] = cardAudioToPB(a)
	}
	return out
}
