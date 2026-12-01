// Command questions lists readers' questions by deck and card, so a creator
// can see where readers get stuck and improve those cards (standing in for a
// dashboard view):
//
//	go run ./cmd/questions            every deck
//	go run ./cmd/questions -deck <id> one deck
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	kpb "rel/contracts/gen/go/rel/knowledge/v1"
	rpb "rel/contracts/gen/go/rel/research/v1"
)

func main() {
	deck := flag.String("deck", "", "only questions asked in this deck")
	target := flag.String("target", "localhost:9090", "gRPC address of Knowledge and Research")
	flag.Parse()

	conn, err := grpc.NewClient(*target, grpc.WithTransportCredentials(insecure.NewCredentials()))
	must(err, "connect")
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	res, err := rpb.NewResearchServiceClient(conn).ListQuestions(ctx, &rpb.ListQuestionsRequest{DeckId: *deck})
	must(err, "list questions")
	if len(res.GetQuestions()) == 0 {
		fmt.Println("No questions yet.")
		return
	}

	// Group by deck, then card, keeping the newest-first order within each.
	type cardKey struct {
		id      string
		version int32
	}
	var deckOrder []string
	byDeck := map[string]map[cardKey][]*rpb.Question{}
	cardOrder := map[string][]cardKey{}
	for _, q := range res.GetQuestions() {
		if byDeck[q.GetDeckId()] == nil {
			byDeck[q.GetDeckId()] = map[cardKey][]*rpb.Question{}
			deckOrder = append(deckOrder, q.GetDeckId())
		}
		k := cardKey{q.GetCardId(), q.GetCardVersion()}
		if byDeck[q.GetDeckId()][k] == nil {
			cardOrder[q.GetDeckId()] = append(cardOrder[q.GetDeckId()], k)
		}
		byDeck[q.GetDeckId()][k] = append(byDeck[q.GetDeckId()][k], q)
	}

	knowledge := kpb.NewKnowledgeServiceClient(conn)
	for _, deckID := range deckOrder {
		title, cards := deckIndex(ctx, knowledge, deckID)
		fmt.Printf("\n%s  (%s)\n", title, deckID)
		for _, k := range cardOrder[deckID] {
			label := fmt.Sprintf("card %s v%d", k.id, k.version)
			if c, ok := cards[k.id]; ok {
				label = fmt.Sprintf("card %d: %s", c.position, c.opening)
				if c.version != k.version {
					label += fmt.Sprintf(" (asked on v%d, now v%d)", k.version, c.version)
				}
			}
			qs := byDeck[deckID][k]
			fmt.Printf("  %s — %d question(s)\n", label, len(qs))
			for _, q := range qs {
				fmt.Printf("    • %s  [%s]\n", q.GetText(), time.Unix(q.GetCreatedAt(), 0).Format("2006-01-02 15:04"))
			}
		}
	}
}

type cardInfo struct {
	position int
	version  int32
	opening  string
}

// deckIndex returns the deck's title and, per card id, its position and
// opening line (the card's first line of text, usually its ## question).
func deckIndex(ctx context.Context, k kpb.KnowledgeServiceClient, deckID string) (string, map[string]cardInfo) {
	cards := map[string]cardInfo{}
	d, err := k.GetPublishedDeck(ctx, &kpb.GetPublishedDeckRequest{DeckId: deckID})
	if err != nil {
		return "(deck not published)", cards
	}
	for i, c := range d.GetCards() {
		opening := ""
		for _, m := range c.GetMediaItems() {
			if t := m.GetText(); t != nil {
				opening = strings.TrimSpace(strings.TrimLeft(strings.SplitN(strings.TrimSpace(t.GetMarkdown()), "\n", 2)[0], "# "))
				break
			}
		}
		cards[c.GetCardId()] = cardInfo{position: i + 1, version: c.GetVersion(), opening: opening}
	}
	return d.GetDeck().GetTitle(), cards
}

func must(err error, what string) {
	if err != nil {
		log.Fatalf("%s: %v", what, err)
	}
}
