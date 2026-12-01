// Command seed creates a sample published deck ("Replication basics", six
// cards) by calling the knowledge service over gRPC, the same way the creator
// dashboard and the Review service will:
//
//  1. create tags            4. create and fill the deck
//  2. create and fill cards  5. validate and submit the deck (cards included)
//  3. add requires relations 6. approve it (standing in for Review)
//
// Run the server first: go run ./cmd/rel, then go run ./cmd/seed.
// Every run creates a new deck; tags are reused.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pb "rel/contracts/gen/go/rel/knowledge/v1"
)

const author = "seed-author"

var source = &pb.Citation{
	SourceId:    "ddia",
	SourceTitle: "Designing Data-Intensive Applications (Martin Kleppmann), chapter 5: Replication",
	Locator:     "Chapter 5",
}

type sampleCard struct {
	key   string
	tags  []string
	texts []string // one text media item (Markdown) per entry: opening, idea, example
	// diagram is an optional Mermaid diagram added after the texts.
	diagram *pb.DiagramContent
}

// The deck's cards, in reading order.
var cards = []sampleCard{
	{"copies", []string{"replication", "distributed-systems"}, []string{
		"## Why would anyone keep several copies of the same data?",
		"Replication means keeping copies of the same data on several machines, called replicas, connected by a network. " +
			"It does three jobs: the system keeps working when a machine fails (availability), data can sit closer to users (lower latency), " +
			"and reads can be spread across machines (more throughput). The hard part is not making copies; it is keeping them in agreement while the data keeps changing.",
		"**Example:** an online shop keeps its product catalogue on three servers in different data centres. If one data centre goes offline, the other two keep serving product pages.",
	}, nil},
	{"leader", []string{"replication"}, []string{
		"## If every replica accepts writes, how do they agree on the order of changes?",
		"In leader-based replication, one replica is the leader and all writes go to it. The leader records each change in its log and sends the log to the other replicas, the followers, " +
			"which apply the changes in exactly the same order. Reads can go to the leader or to any follower. PostgreSQL, MySQL and MongoDB all work this way by default.",
		"**Example:** in a MongoDB replica set the primary accepts every write and records it in its oplog; the secondaries copy the oplog and replay it.",
	}, &pb.DiagramContent{
		Syntax: pb.DiagramSyntax_DIAGRAM_SYNTAX_MERMAID,
		Source: "graph LR\n  C[Client] -->|writes| L[Leader]\n  L -->|change log| F1[Follower 1]\n  L -->|change log| F2[Follower 2]\n  C -.->|reads| F1",
		Alt:    "A client sends writes to the leader. The leader sends its change log to two followers. Reads can go to a follower.",
	}},
	{"sync-async", []string{"replication"}, []string{
		"## Should the leader wait for followers before telling the client a write succeeded?",
		"With synchronous replication the leader waits until a follower confirms it has the change. The follower is then guaranteed to be up to date, but if it is slow or down, writes stall. " +
			"With asynchronous replication the leader confirms immediately: writes are fast, but if the leader fails, changes it had not yet sent are lost. " +
			"A common compromise is one synchronous follower and the rest asynchronous.",
		"**Example:** PostgreSQL makes chosen standbys synchronous through its `synchronous_standby_names` setting; all other standbys replicate asynchronously.",
	}, nil},
	{"lag", []string{"replication", "consistency"}, []string{
		"## Why might two people see different data at the same moment?",
		"With asynchronous replication, followers trail the leader. This delay is replication lag. It is usually a fraction of a second, but under heavy load or network trouble it can grow to seconds or minutes. " +
			"A read served by a lagging follower returns stale data. If writes stop, followers eventually catch up; this guarantee is called eventual consistency.",
		"**Example:** you change your profile picture, refresh, and still see the old one, because your refresh was served by a follower that had not yet received the change.",
	}, nil},
	{"read-your-writes", []string{"consistency"}, []string{
		"## How do you make sure users always see their own changes?",
		"Read-your-writes consistency guarantees that a user always sees the updates they made themselves, even if other users may briefly see older data. " +
			"Common techniques: read anything the user may have changed from the leader; for a short time after a user writes, send all their reads to the leader; " +
			"or remember the time of the user's last write and only read from followers that have caught up to it.",
		"**Example:** a social network serves your own profile from the leader and everyone else's profiles from followers.",
	}, nil},
	{"failover", []string{"replication", "distributed-systems"}, []string{
		"## What happens when the leader itself fails?",
		"Failover replaces a failed leader: the system notices the failure, usually through a timeout; chooses a new leader, ideally the most up-to-date follower; and points writes to it. " +
			"Two risks: with asynchronous replication, the old leader's unsent writes are lost, and if the old leader comes back still believing it is the leader, two nodes accept writes at once, which is called split brain.",
		"**Example:** when a MongoDB primary is unreachable for longer than `electionTimeoutMillis` (10 seconds by default), the secondaries hold an election and promote a new primary.",
	}, nil},
}

// requires lists "card requires card" relations by key: each card depends on
// the cards it builds on. The deck's order must respect them.
var requires = [][2]string{
	{"leader", "copies"},
	{"sync-async", "leader"},
	{"lag", "sync-async"},
	{"read-your-writes", "lag"},
	{"failover", "leader"},
}

var checks = []*pb.Check{
	{Id: "k1", Prompt: "Why can asynchronous replication lose writes when the leader fails?",
		Answer: "The leader confirms writes before followers have copied them; if it fails, those writes exist nowhere else."},
	{Id: "k2", Prompt: "Name one way to give users read-your-writes consistency.",
		Answer: "Read data the user may have changed from the leader, or only read from followers that have caught up to the user's last write."},
}

var tags = []*pb.Tag{
	{Slug: "replication", Name: "Replication"},
	{Slug: "distributed-systems", Name: "Distributed systems"},
	{Slug: "consistency", Name: "Consistency"},
}

func main() {
	addr := os.Getenv("REL_GRPC_TARGET")
	if addr == "" {
		addr = "localhost:9090"
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	must(err, "connect")
	defer conn.Close()
	client := pb.NewKnowledgeServiceClient(conn)

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "x-user-id", author)

	fmt.Println("1. tags")
	for _, t := range tags {
		_, err := client.CreateTag(ctx, &pb.CreateTagRequest{Tag: t})
		if status.Code(err) == codes.AlreadyExists {
			fmt.Printf("   %-20s already exists\n", t.Slug)
			continue
		}
		must(err, "create tag "+t.Slug)
		fmt.Printf("   %-20s created\n", t.Slug)
	}

	fmt.Println("2. cards")
	ids := map[string]string{}
	var refs []*pb.CardRef
	for _, c := range cards {
		created, err := client.CreateCardDraft(ctx, &pb.CreateCardDraftRequest{})
		must(err, "create card "+c.key)
		id := created.GetCard().GetId()
		var items []*pb.MediaItem
		for i, text := range c.texts {
			items = append(items, &pb.MediaItem{
				Id: fmt.Sprintf("t%d", i+1), Type: pb.MediaType_MEDIA_TYPE_TEXT,
				Content: &pb.MediaItem_Text{Text: &pb.TextContent{Markdown: text}},
			})
		}
		if c.diagram != nil {
			items = append(items, &pb.MediaItem{
				Id: "d1", Type: pb.MediaType_MEDIA_TYPE_DIAGRAM,
				Content: &pb.MediaItem_Diagram{Diagram: c.diagram},
			})
		}
		_, err = client.UpdateCardDraft(ctx, &pb.UpdateCardDraftRequest{
			CardId: id, MediaItems: items, Tags: c.tags,
			Provenance: &pb.Provenance{Citations: []*pb.Citation{source}},
		})
		must(err, "update card "+c.key)
		ids[c.key] = id
		refs = append(refs, &pb.CardRef{CardId: id, Version: 1})
		fmt.Printf("   %-20s %s\n", c.key, id)
	}

	fmt.Println("3. relations")
	var relationIDs []string
	for _, r := range requires {
		res, err := client.AddRelation(ctx, &pb.AddRelationRequest{
			From: &pb.NodeRef{Kind: pb.NodeKind_NODE_KIND_CARD, Id: ids[r[0]]},
			To:   &pb.NodeRef{Kind: pb.NodeKind_NODE_KIND_CARD, Id: ids[r[1]]},
			Type: pb.RelationType_RELATION_TYPE_REQUIRES,
		})
		must(err, "add relation")
		relationIDs = append(relationIDs, res.GetRelation().GetId())
		fmt.Printf("   %s requires %s\n", r[0], r[1])
	}

	fmt.Println("4. deck")
	deck, err := client.CreateDeckDraft(ctx, &pb.CreateDeckDraftRequest{})
	must(err, "create deck")
	deckID := deck.GetDeck().GetId()
	_, err = client.UpdateDeckDraft(ctx, &pb.UpdateDeckDraftRequest{
		DeckId: deckID, Title: "Replication basics", Cards: refs,
		Tags: []string{"replication", "distributed-systems"}, Checks: checks,
	})
	must(err, "update deck")
	fmt.Printf("   Replication basics   %s\n", deckID)

	fmt.Println("5. validate and submit")
	check, err := client.ValidateDeck(ctx, &pb.ValidateDeckRequest{DeckId: deckID})
	must(err, "validate deck")
	fmt.Printf("   errors: %d, closure warnings: %d\n", len(check.GetErrors()), len(check.GetClosureGaps()))
	for _, e := range check.GetErrors() {
		fmt.Println("   -", e)
	}
	submitted, err := client.Submit(ctx, &pb.SubmitRequest{Kind: pb.SubjectKind_SUBJECT_KIND_DECK, Id: deckID, RelationIds: relationIDs})
	must(err, "submit deck")
	fmt.Printf("   in review: %d versions (deck + cards), %d relations\n", len(submitted.GetVersions()), len(submitted.GetRelationIds()))

	fmt.Println("6. approve (standing in for Review)")
	_, err = client.ApplyDecision(ctx, &pb.ApplyDecisionRequest{
		Outcome: pb.DecisionOutcome_DECISION_OUTCOME_APPROVE, Versions: submitted.GetVersions(),
		RelationIds: submitted.GetRelationIds(), DecidedAt: time.Now().Unix(),
	})
	must(err, "approve")

	published, err := client.GetPublishedDeck(ctx, &pb.GetPublishedDeckRequest{DeckId: deckID})
	must(err, "read published deck")
	fmt.Printf("   published %q v%d with %d cards, hash %s\n", published.GetDeck().GetTitle(), published.GetDeck().GetVersion(),
		len(published.GetCards()), published.GetDeck().GetContentHash())
}

func must(err error, what string) {
	if err != nil {
		log.Fatalf("%s: %v", what, err)
	}
}
