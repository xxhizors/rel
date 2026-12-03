// Command relify applies a Research proposal: accepted items become Knowledge
// drafts, through Knowledge's gRPC API, owned by the creator.
//
//	go run ./cmd/relify -proposal research/proposals/frontend-stack.yaml -accept-all
//
// Flags stand in for steps people will take in the dashboard later:
//
//	-accept-all  the creator accepts every pending item unchanged
//	-publish     the creator submits each deck and track, and Review approves
//
//	-lint        only check the proposal (card heights, the visual test) and stop
//
// Without -publish, everything stays a draft, as Research's rules require.
// Every run prints the lint first; it never blocks applying.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"slices"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	"rel/cmd/internal/assets"
	kpb "rel/contracts/gen/go/rel/knowledge/v1"
	"rel/research/domain"
	"rel/research/repository"
	"rel/research/service"
)

func main() {
	path := flag.String("proposal", "", "proposal file (YAML)")
	acceptAll := flag.Bool("accept-all", false, "accept every pending item (stands in for the creator)")
	publish := flag.Bool("publish", false, "submit and approve the applied decks and tracks (stands in for the creator and Review)")
	out := flag.String("out", "", "write the applied proposal, with Knowledge ids, to this file")
	creator := flag.String("as", "seed-author", "creator user id (x-user-id)")
	target := flag.String("target", "localhost:9090", "Knowledge gRPC address")
	lintOnly := flag.Bool("lint", false, "only check the proposal: card heights on a phone and the visual test (spec 0.5); needs no server")
	flag.Parse()
	if *path == "" {
		flag.Usage()
		os.Exit(2)
	}

	p, err := repository.LoadProposalFile(*path)
	must(err, "load proposal")
	printFindings(Lint(p))
	if *lintOnly {
		return
	}
	if *acceptAll {
		p = p.AcceptAll()
	}

	conn, err := grpc.NewClient(*target, grpc.WithTransportCredentials(insecure.NewCredentials()))
	must(err, "connect")
	defer conn.Close()
	knowledge := kpb.NewKnowledgeServiceClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "x-user-id", *creator)

	refuseDuplicates(ctx, knowledge, p)
	p = uploadFiles(ctx, knowledge, p)

	fmt.Printf("Applying proposal %s (spec %s, %s) as drafts\n", p.ID, p.SpecVersion, p.Model)
	applied, err := service.NewApplyService(knowledge).Apply(ctx, p)
	if applied != nil && *out != "" {
		must(repository.SaveProposalFile(*out, applied), "save applied proposal")
		fmt.Printf("  wrote %s\n", *out)
	}
	must(err, "apply")
	fmt.Printf("  in Knowledge: %d cards, %d relations, %d decks, %d tracks (new and edited ones as drafts)\n",
		count(applied.Cards, func(c *domain.ProposedCard) bool { return c.KnowledgeID != "" }),
		count(applied.Relations, func(r *domain.ProposedRelation) bool { return r.KnowledgeID != "" }),
		count(applied.Decks, func(d *domain.ProposedDeck) bool { return d.KnowledgeID != "" }),
		count(applied.Tracks, func(t *domain.ProposedTrack) bool { return t.KnowledgeID != "" }))

	if *publish {
		publishAll(ctx, knowledge, p, applied)
	}
}

// uploadFiles uploads the files cards bring in (images, video, …) that are not
// in Knowledge yet, and returns the proposal with their asset ids. Paths are
// relative to the working directory (run relify from the repo root). Already
// uploaded files keep their ids in the applied file, so a re-run uploads
// nothing twice.
func uploadFiles(ctx context.Context, k kpb.KnowledgeServiceClient, p *domain.Proposal) *domain.Proposal {
	files := p.PendingFiles()
	if len(files) == 0 {
		return p
	}
	ids := make(map[string]string, len(files))
	for _, f := range files {
		id, err := assets.Upload(ctx, k, f)
		must(err, "upload")
		ids[f] = id
	}
	fmt.Printf("  uploaded %d files\n", len(files))
	return p.WithUploadedFiles(ids)
}

// refuseDuplicates stops before writing anything when a deck with the same
// title is already published: running a proposal twice would duplicate it.
func refuseDuplicates(ctx context.Context, k kpb.KnowledgeServiceClient, p *domain.Proposal) {
	res, err := k.ListPublishedDecks(ctx, &kpb.ListPublishedDecksRequest{})
	must(err, "list published decks")
	for _, d := range p.Decks {
		if d.KnowledgeID != "" || !d.Status.Applies() {
			continue
		}
		for _, pub := range res.GetDecks() {
			if pub.GetTitle() == d.Title {
				log.Fatalf("deck %q is already published (%s); refusing to create a duplicate", d.Title, pub.GetDeckId())
			}
		}
	}
}

// publishAll submits what this run created or changed (before → p): each new
// or edited deck in proposal order with the relations that start from it or its cards,
// then new or edited tracks, nested tracks first. It stands in for the
// creator (Submit) and the Review service (ApplyDecision).
func publishAll(ctx context.Context, k kpb.KnowledgeServiceClient, before, p *domain.Proposal) {
	wasApplied := map[string]bool{}
	for _, d := range before.Decks {
		wasApplied["deck:"+d.Key] = d.KnowledgeID != "" && d.Status != domain.ItemEdited
	}
	for _, r := range before.Relations {
		wasApplied["relation:"+r.Key] = r.KnowledgeID != "" && r.Status != domain.ItemEdited
	}
	for _, t := range before.Tracks {
		wasApplied["track:"+t.Key] = t.KnowledgeID != "" && t.Status != domain.ItemEdited
	}
	fmt.Println("Publishing (standing in for the creator and Review)")
	cardIDs := map[string]string{}
	for _, c := range p.Cards {
		cardIDs[c.Key] = c.KnowledgeID
	}
	submitted := map[string]bool{}
	for _, r := range p.Relations {
		submitted[r.KnowledgeID] = wasApplied["relation:"+r.Key]
	}
	for _, d := range p.Decks {
		if d.KnowledgeID == "" || wasApplied["deck:"+d.Key] {
			continue
		}
		var rels []string
		for _, r := range p.Relations {
			if r.KnowledgeID == "" || submitted[r.KnowledgeID] {
				continue
			}
			fromDeck := r.From.Kind == domain.NodeDeck && r.From.Key == d.Key
			fromCard := r.From.Kind == domain.NodeCard && slices.Contains(d.Cards, r.From.Key)
			if fromDeck || fromCard {
				rels = append(rels, r.KnowledgeID)
				submitted[r.KnowledgeID] = true
			}
		}
		check, err := k.ValidateDeck(ctx, &kpb.ValidateDeckRequest{DeckId: d.KnowledgeID})
		must(err, "validate deck "+d.Key)
		for _, e := range check.GetErrors() {
			fmt.Printf("    error: %s\n", e)
		}
		for _, g := range check.GetClosureGaps() {
			fmt.Printf("    warning: card %s requires %s, which is neither in this deck nor in a deck it requires\n", g.GetCardId(), g.GetMissingCardId())
		}
		approve(ctx, k, kpb.SubjectKind_SUBJECT_KIND_DECK, d.KnowledgeID, rels)
		fmt.Printf("  published deck %-42q %d relations\n", d.Title, len(rels))
	}
	for _, r := range p.Relations {
		if r.KnowledgeID != "" && !submitted[r.KnowledgeID] {
			fmt.Printf("  note: relation %s starts outside every deck and stays a draft\n", r.Key)
		}
	}
	for _, t := range p.TracksInDependencyOrder() {
		if t.KnowledgeID == "" || wasApplied["track:"+t.Key] {
			continue
		}
		check, err := k.ValidateTrack(ctx, &kpb.ValidateTrackRequest{TrackId: t.KnowledgeID})
		must(err, "validate track "+t.Key)
		for _, e := range check.GetErrors() {
			fmt.Printf("    error: %s\n", e)
		}
		approve(ctx, k, kpb.SubjectKind_SUBJECT_KIND_TRACK, t.KnowledgeID, nil)
		fmt.Printf("  published track %q\n", t.Title)
	}
}

func approve(ctx context.Context, k kpb.KnowledgeServiceClient, kind kpb.SubjectKind, id string, relations []string) {
	submitted, err := k.Submit(ctx, &kpb.SubmitRequest{Kind: kind, Id: id, RelationIds: relations})
	must(err, "submit "+id)
	_, err = k.ApplyDecision(ctx, &kpb.ApplyDecisionRequest{
		Outcome: kpb.DecisionOutcome_DECISION_OUTCOME_APPROVE, Versions: submitted.GetVersions(),
		RelationIds: submitted.GetRelationIds(), DecidedAt: time.Now().Unix(),
	})
	must(err, "approve "+id)
}

func count[T any](xs []*T, keep func(*T) bool) int {
	n := 0
	for _, x := range xs {
		if keep(x) {
			n++
		}
	}
	return n
}

func must(err error, what string) {
	if err != nil {
		log.Fatalf("%s: %v", what, err)
	}
}
