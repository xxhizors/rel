// Command narrate records the narration of published cards, so their decks
// can be listened to (relify spec, "Spoken scripts"):
//
//	go run ./cmd/narrate -deck <deck id>
//	go run ./cmd/narrate -all
//
// For every card in the deck whose published version has narration but no
// recording of it, it speaks the narration with the macOS voice (`say`),
// uploads the audio to Knowledge's asset store and records it with
// SetCardAudio. A card whose narration changed gets a new recording; one
// already recorded is skipped unless -force is given. Run it as the cards'
// author (-as), like relify.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	"rel/cmd/internal/assets"
	kpb "rel/contracts/gen/go/rel/knowledge/v1"
)

func main() {
	deckID := flag.String("deck", "", "deck id to narrate")
	all := flag.Bool("all", false, "narrate every published deck")
	voice := flag.String("voice", "Samantha", "macOS voice (see `say -v '?'`)")
	rate := flag.Int("rate", 175, "speaking rate in words per minute")
	force := flag.Bool("force", false, "record again even when a recording exists")
	creator := flag.String("as", "seed-author", "the cards' author (x-user-id)")
	target := flag.String("target", "localhost:9090", "Knowledge gRPC address")
	flag.Parse()
	if *deckID == "" && !*all {
		flag.Usage()
		os.Exit(2)
	}

	conn, err := grpc.NewClient(*target, grpc.WithTransportCredentials(insecure.NewCredentials()))
	must(err, "connect")
	defer conn.Close()
	k := kpb.NewKnowledgeServiceClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "x-user-id", *creator)

	decks := []string{*deckID}
	if *all {
		res, err := k.ListPublishedDecks(ctx, &kpb.ListPublishedDecksRequest{})
		must(err, "list decks")
		decks = decks[:0]
		for _, d := range res.GetDecks() {
			decks = append(decks, d.GetDeckId())
		}
	}
	dir, err := os.MkdirTemp("", "rel-narrate-")
	must(err, "temp dir")
	defer os.RemoveAll(dir)

	n := narrator{k: k, dir: dir, voice: *voice, rate: *rate, force: *force}
	recorded, skipped := 0, 0
	for _, id := range decks {
		r, s := n.deck(ctx, id)
		recorded, skipped = recorded+r, skipped+s
	}
	fmt.Printf("recorded %d cards, %d already recorded or without narration\n", recorded, skipped)
}

type narrator struct {
	k     kpb.KnowledgeServiceClient
	dir   string
	voice string
	rate  int
	force bool
}

// VoiceName is how a recording names the voice that spoke it.
func VoiceName(voice string) string { return "macos-say:" + voice }

func (n *narrator) deck(ctx context.Context, deckID string) (recorded, skipped int) {
	res, err := n.k.GetPublishedDeck(ctx, &kpb.GetPublishedDeckRequest{DeckId: deckID})
	must(err, "get deck "+deckID)
	has := map[string]bool{}
	for _, a := range res.GetAudio() {
		has[a.GetCardId()] = true
	}
	fmt.Printf("%s (%d cards)\n", res.GetDeck().GetTitle(), len(res.GetCards()))
	for i, c := range res.GetCards() {
		if c.GetNarration() == "" || (has[c.GetCardId()] && !n.force) {
			skipped++
			continue
		}
		file := filepath.Join(n.dir, fmt.Sprintf("%s-v%d.m4a", c.GetCardId(), c.GetVersion()))
		ms, err := n.speak(c.GetNarration(), file)
		must(err, "speak card "+c.GetCardId())
		assetID, err := assets.Upload(ctx, n.k, file)
		must(err, "upload")
		_, err = n.k.SetCardAudio(ctx, &kpb.SetCardAudioRequest{
			CardId: c.GetCardId(), Version: c.GetVersion(), Voice: VoiceName(n.voice), AssetId: assetID, DurationMs: ms,
		})
		must(err, "record card "+c.GetCardId())
		fmt.Printf("  card %2d: %.0fs\n", i+1, float64(ms)/1000)
		recorded++
	}
	return recorded, skipped
}

// speak writes the narration as AAC audio (.m4a) and returns its length.
func (n *narrator) speak(text, file string) (int64, error) {
	in := file + ".txt"
	if err := os.WriteFile(in, []byte(text), 0o600); err != nil {
		return 0, err
	}
	// The text goes through a file, never the command line.
	cmd := exec.Command("say", "-v", n.voice, "-r", strconv.Itoa(n.rate), "-f", in, "-o", file, "--data-format=aac")
	if out, err := cmd.CombinedOutput(); err != nil {
		return 0, fmt.Errorf("say: %v: %s", err, out)
	}
	out, err := exec.Command("afinfo", file).Output()
	if err != nil {
		return 0, fmt.Errorf("afinfo: %w", err)
	}
	return DurationMs(string(out))
}

var reDuration = regexp.MustCompile(`estimated duration: ([0-9.]+) sec`)

// DurationMs reads the length afinfo reports for an audio file.
func DurationMs(afinfo string) (int64, error) {
	m := reDuration.FindStringSubmatch(afinfo)
	if m == nil {
		return 0, fmt.Errorf("afinfo reported no duration")
	}
	sec, err := strconv.ParseFloat(m[1], 64)
	if err != nil || sec <= 0 {
		return 0, fmt.Errorf("afinfo duration %q", m[1])
	}
	return int64(sec*1000 + 0.5), nil
}

func must(err error, what string) {
	if err != nil {
		log.Fatalf("%s: %v", what, err)
	}
}
