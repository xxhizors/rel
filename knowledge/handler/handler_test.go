package handler

import (
	"context"
	"errors"
	"testing"

	. "github.com/petergtz/pegomock/v4"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pb "rel/contracts/gen/go/rel/knowledge/v1"
	"rel/knowledge/domain"
	"rel/knowledge/repository"
	"rel/knowledge/service"
	"rel/pkg/lib"
)

func withUser(id string) context.Context {
	return metadata.NewIncomingContext(context.Background(), metadata.Pairs(UserIDHeader, id))
}

func TestRequestContextCarriesTheUser(t *testing.T) {
	cctx := requestContext(withUser("u1"))
	id, cerr := cctx.GetUserID(cctx)
	if cerr.IsNotEmpty() || id != "u1" {
		t.Fatalf("user = %q, %v", id, cerr.Error)
	}
	anon := requestContext(context.Background())
	if _, cerr := anon.GetUserID(anon); cerr.IsEmpty() {
		t.Fatal("no metadata must mean no user")
	}
}

func TestToStatus(t *testing.T) {
	tests := []struct {
		code lib.ErrorCode
		want codes.Code
	}{
		{lib.ErrorCodeInvalidRequest, codes.InvalidArgument},
		{lib.ErrorCodeInvalidUser, codes.Unauthenticated},
		{lib.ErrorCodeForbidden, codes.PermissionDenied},
		{lib.ErrorCodeNotFound, codes.NotFound},
		{lib.ErrorCodeUnprocessableEntity, codes.FailedPrecondition},
		{repository.ErrCodeAlreadyExists, codes.AlreadyExists},
		{repository.ErrCodeMongoError, codes.Internal},
		{repository.ErrCodeGraphError, codes.Internal},
	}
	for _, tt := range tests {
		t.Run(string(tt.code), func(t *testing.T) {
			err := toStatus(lib.CustomError{Code: tt.code, Error: errors.New("boom")})
			if got := status.Code(err); got != tt.want {
				t.Fatalf("code = %v, want %v", got, tt.want)
			}
		})
	}
	if toStatus(lib.CustomError{}) != nil {
		t.Fatal("no error must map to nil")
	}
}

func TestCardVersionRoundTrip(t *testing.T) {
	in := &pb.UpdateCardDraftRequest{
		CardId: "c1",
		MediaItems: []*pb.MediaItem{
			{Id: "t1", Type: pb.MediaType_MEDIA_TYPE_TEXT, Content: &pb.MediaItem_Text{Text: &pb.TextContent{Markdown: "an idea"}}},
			{Id: "i1", Type: pb.MediaType_MEDIA_TYPE_IMAGE, Content: &pb.MediaItem_Image{Image: &pb.ImageContent{AssetId: "a1", Alt: "diagram"}}},
			{Id: "d1", Type: pb.MediaType_MEDIA_TYPE_DIAGRAM, Content: &pb.MediaItem_Diagram{Diagram: &pb.DiagramContent{Syntax: pb.DiagramSyntax_DIAGRAM_SYNTAX_MERMAID, Source: "graph LR; A-->B", Alt: "A to B"}}},
		},
		Provenance: &pb.Provenance{
			Citations:  []*pb.Citation{{SourceId: "s1", SourceTitle: "DDIA", Locator: "ch. 5", Excerpt: "q"}},
			Generation: &pb.Generation{Auto: true, Metadata: map[string]string{"model": "m"}},
		},
	}
	items := mediaItemsFromPB(in.GetMediaItems())
	prov := provenanceFromPB(in.GetProvenance())
	if items[1].Type != domain.MediaImage || items[1].Image.AssetID != "a1" || items[2].Diagram.Syntax != domain.DiagramMermaid ||
		prov.Citations[0].Locator != "ch. 5" || !prov.Generation.Auto {
		t.Fatalf("proto → domain lost data: %+v %+v", items, prov)
	}
	out := cardVersionToPB(&domain.CardVersion{CardID: "c1", Version: 3, Status: domain.StatusInReview, MediaItems: items, Provenance: prov})
	if out.GetStatus() != pb.VersionStatus_VERSION_STATUS_IN_REVIEW || out.GetVersion() != 3 ||
		out.GetMediaItems()[1].GetImage().GetAlt() != "diagram" || out.GetMediaItems()[2].GetDiagram().GetSource() != "graph LR; A-->B" || out.GetProvenance().GetGeneration().GetMetadata()["model"] != "m" {
		t.Fatalf("domain → proto lost data: %+v", out)
	}
}

func TestEnumMapsAreComplete(t *testing.T) {
	if len(statusToPB) != 3 || len(mediaTypeToPB) != 6 || len(diagramSyntaxToPB) != 1 || len(nodeKindToPB) != 2 || len(relationTypeToPB) != 5 || len(subjectKindToPB) != 3 {
		t.Fatal("an enum value is missing a proto mapping")
	}
	if relationTypeFromPB[pb.RelationType_RELATION_TYPE_UNSPECIFIED] != "" {
		t.Fatal("unspecified must map to the zero value so the domain rejects it")
	}
}

func newHandler(t *testing.T) (*KnowledgeHandler, *service.MockBaseCardService, *service.MockBasePublishingService) {
	cards := service.NewMockBaseCardService(WithT(t))
	pub := service.NewMockBasePublishingService(WithT(t))
	return NewKnowledgeHandler(&Services{Cards: cards, Publishing: pub}), cards, pub
}

func TestUpdateCardDraftHandler(t *testing.T) {
	h, cards, _ := newHandler(t)
	saved := &service.CardWithVersion{
		Card:    &domain.Card{ID: "c1", AuthorID: "u1"},
		Version: &domain.CardVersion{CardID: "c1", Version: 1, Status: domain.StatusDraft, Tags: []string{"raft"}},
	}
	When(cards.UpdateCardDraft(Any[lib.CustomContext](), Eq("c1"), Any[*service.CardDraftContent]())).ThenReturn(saved, lib.CustomError{})

	res, err := h.UpdateCardDraft(withUser("u1"), &pb.UpdateCardDraftRequest{CardId: "c1", Tags: []string{"raft"},
		MediaItems: []*pb.MediaItem{{Id: "t1", Type: pb.MediaType_MEDIA_TYPE_TEXT, Content: &pb.MediaItem_Text{Text: &pb.TextContent{Markdown: "x"}}}}})
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if res.GetCard().GetAuthorId() != "u1" || res.GetVersion().GetStatus() != pb.VersionStatus_VERSION_STATUS_DRAFT {
		t.Fatalf("response = %+v", res)
	}
	ctx, _, content := cards.VerifyWasCalledOnce().UpdateCardDraft(Any[lib.CustomContext](), Any[string](), Any[*service.CardDraftContent]()).GetCapturedArguments()
	if id, _ := ctx.GetUserID(ctx); id != "u1" {
		t.Fatalf("user not passed to the service: %q", id)
	}
	if len(content.MediaItems) != 1 || content.MediaItems[0].Type != domain.MediaText || content.Tags[0] != "raft" {
		t.Fatalf("content not mapped: %+v", content)
	}
}

func TestHandlerReturnsGRPCStatus(t *testing.T) {
	h, cards, _ := newHandler(t)
	When(cards.UpdateCardDraft(Any[lib.CustomContext](), Any[string](), Any[*service.CardDraftContent]())).
		ThenReturn(nil, lib.CustomError{Code: lib.ErrorCodeUnprocessableEntity, Error: errors.New("in review")})
	_, err := h.UpdateCardDraft(withUser("u1"), &pb.UpdateCardDraftRequest{CardId: "c1"})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("code = %v", status.Code(err))
	}
}

func TestSubmitAndApplyDecisionHandlers(t *testing.T) {
	h, _, pub := newHandler(t)
	When(pub.Submit(Any[lib.CustomContext](), Any[*service.SubmitRequest]())).ThenReturn(&service.SubmitResult{
		Versions:    []domain.VersionRef{{Kind: domain.SubjectDeck, ID: "d1", Version: 1}, {Kind: domain.SubjectCard, ID: "c1", Version: 1}},
		ClosureGaps: []service.ClosureGap{{CardID: "c1", MissingCardID: "c0"}},
	}, lib.CustomError{})
	res, err := h.Submit(withUser("u1"), &pb.SubmitRequest{Kind: pb.SubjectKind_SUBJECT_KIND_DECK, Id: "d1"})
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if len(res.GetVersions()) != 2 || res.GetVersions()[1].GetKind() != pb.SubjectKind_SUBJECT_KIND_CARD || res.GetClosureGaps()[0].GetMissingCardId() != "c0" {
		t.Fatalf("response = %+v", res)
	}
	_, req := pub.VerifyWasCalledOnce().Submit(Any[lib.CustomContext](), Any[*service.SubmitRequest]()).GetCapturedArguments()
	if req.Kind != domain.SubjectDeck || req.ID != "d1" {
		t.Fatalf("request not mapped: %+v", req)
	}

	_, err = h.ApplyDecision(context.Background(), &pb.ApplyDecisionRequest{
		Outcome: pb.DecisionOutcome_DECISION_OUTCOME_APPROVE, DecidedAt: 9,
		Versions: []*pb.VersionRef{{Kind: pb.SubjectKind_SUBJECT_KIND_DECK, Id: "d1", Version: 1}},
	})
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	_, decision := pub.VerifyWasCalledOnce().ApplyDecision(Any[lib.CustomContext](), Any[*service.ApplyDecisionRequest]()).GetCapturedArguments()
	if decision.Outcome != service.OutcomeApprove || decision.DecidedAt != 9 || decision.Versions[0].ID != "d1" {
		t.Fatalf("decision not mapped: %+v", decision)
	}
}
