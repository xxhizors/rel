// Command covers gives published decks a cover image. It stands in for a
// creator setting a deck's cover in the dashboard, and for Review approving
// the new deck version:
//
//	go run ./cmd/covers -dir content/covers
//
// For every published deck without a cover whose title matches an image
// (content/covers/<slug-of-title>.png), it uploads the image through
// Knowledge's checked upload, saves a new deck version with the cover (same
// cards, tags and checks), then submits and approves it.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	kpb "rel/contracts/gen/go/rel/knowledge/v1"
)

func main() {
	dir := flag.String("dir", "content/covers", "folder of <slug-of-deck-title>.png images")
	creator := flag.String("as", "seed-author", "creator user id (x-user-id); must be the decks' author")
	target := flag.String("target", "localhost:9090", "Knowledge gRPC address")
	flag.Parse()

	conn, err := grpc.NewClient(*target, grpc.WithTransportCredentials(insecure.NewCredentials()))
	must(err, "connect")
	defer conn.Close()
	k := kpb.NewKnowledgeServiceClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "x-user-id", *creator)

	decks, err := k.ListPublishedDecks(ctx, &kpb.ListPublishedDecksRequest{})
	must(err, "list published decks")
	for _, d := range decks.GetDecks() {
		path := filepath.Join(*dir, slug(d.GetTitle())+".png")
		switch {
		case d.GetCoverAssetId() != "":
			fmt.Printf("  %-45q has a cover\n", d.GetTitle())
			continue
		case !exists(path):
			fmt.Printf("  %-45q no image at %s\n", d.GetTitle(), path)
			continue
		}
		assetID := upload(ctx, k, path)
		version := setCover(ctx, k, d.GetDeckId(), assetID)
		fmt.Printf("  %-45q cover %s, published v%d\n", d.GetTitle(), assetID, version)
	}
}

// upload records the image as an asset and PUTs the file to the presigned
// URL, which only accepts exactly this type, size and SHA-256.
func upload(ctx context.Context, k kpb.KnowledgeServiceClient, path string) string {
	data, err := os.ReadFile(path)
	must(err, "read "+path)
	sum := sha256.Sum256(data)
	res, err := k.CreateAssetUpload(ctx, &kpb.CreateAssetUploadRequest{
		Type: kpb.MediaType_MEDIA_TYPE_IMAGE, MimeType: "image/png",
		SizeBytes: int64(len(data)), Sha256: hex.EncodeToString(sum[:]),
	})
	must(err, "create upload for "+path)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, res.GetUploadUrl(), bytes.NewReader(data))
	must(err, "build upload")
	for name, value := range res.GetUploadHeaders() {
		req.Header.Set(name, value)
	}
	req.ContentLength = int64(len(data))
	resp, err := http.DefaultClient.Do(req)
	must(err, "upload "+path)
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		log.Fatalf("upload %s: storage answered %s", path, resp.Status)
	}
	return res.GetAsset().GetId()
}

// setCover saves a new deck version that only adds the cover, then submits
// and approves it. Returns the published version number.
func setCover(ctx context.Context, k kpb.KnowledgeServiceClient, deckID, assetID string) int32 {
	deck, err := k.GetDeck(ctx, &kpb.GetDeckRequest{DeckId: deckID})
	must(err, "get deck "+deckID)
	versions := deck.GetVersions()
	latest := versions[len(versions)-1]
	if latest.GetStatus() != kpb.VersionStatus_VERSION_STATUS_PUBLISHED {
		log.Fatalf("deck %s: latest version is %s, not published; finish it first", deckID, latest.GetStatus())
	}
	_, err = k.UpdateDeckDraft(ctx, &kpb.UpdateDeckDraftRequest{
		DeckId: deckID, Title: latest.GetTitle(), Cards: latest.GetCards(), Tags: latest.GetTags(),
		Checks: latest.GetChecks(), Generation: latest.GetGeneration(), CoverAssetId: assetID,
	})
	must(err, "new version of deck "+deckID)
	submitted, err := k.Submit(ctx, &kpb.SubmitRequest{Kind: kpb.SubjectKind_SUBJECT_KIND_DECK, Id: deckID})
	must(err, "submit deck "+deckID)
	_, err = k.ApplyDecision(ctx, &kpb.ApplyDecisionRequest{
		Outcome: kpb.DecisionOutcome_DECISION_OUTCOME_APPROVE, Versions: submitted.GetVersions(), DecidedAt: time.Now().Unix(),
	})
	must(err, "approve deck "+deckID)
	return submitted.GetVersions()[0].GetVersion()
}

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// slug turns "Next.js App Router" into "next-js-app-router".
func slug(title string) string {
	return strings.Trim(nonAlnum.ReplaceAllString(strings.ToLower(title), "-"), "-")
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func must(err error, what string) {
	if err != nil {
		log.Fatalf("%s: %v", what, err)
	}
}
