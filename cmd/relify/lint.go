package main

import (
	"fmt"
	"image"
	_ "image/jpeg" // image sizes for the height estimate
	_ "image/png"
	"math"
	"os"
	"regexp"
	"strings"

	"rel/research/domain"
)

// The reader shows a card below its header in 590px of an iPhone 13 screen
// (relify spec, "Cards"). A card may run a little long (about one short
// scroll) before it should be split; much shorter and the screen is empty.
const (
	screenPx  = 590.0
	overShare = 1.18
	thinShare = 0.55
)

// Height model, fitted to 90 measured cards (the week-in-the-world track,
// December 2026): mean error 27px, nine in ten within 60px. Lengths are in
// characters, so the model does not depend on the reader's fonts loading.
const (
	pxBase       = 35.0
	pxItem       = 33.0  // gap and margin around each media item
	pxHeading    = 18.0  // per wrapped line of the ## question (22 chars)
	pxTextLine   = 16.5  // per wrapped line of body text (34 chars)
	pxBlock      = 7.5   // per paragraph or list item
	pxImageScale = 0.6   // of the picture's drawn height
	pxCaption    = 25.0  // per caption line (48 chars)
	pxChart      = 204.0 // a Mermaid xychart
	pxGraphScale = 0.7   // of a flow's drawn height
	pxTimeline   = 19.5  // per wrapped timeline event (30 chars)

	cardWidthPx  = 358.0 // 390px screen less the reader's side padding
	imageMaxPx   = 304.0 // images are at most 36vh high
	diagramMaxPx = 338.0 // diagrams at most 40vh
	graphLevelPx = 80.0  // one row of boxes in a top-to-bottom flow
)

// Finding is one thing lint wants the writer to look at.
type Finding struct {
	Where string // card or deck key
	What  string
}

// Lint estimates every card's height on a phone and checks the visuals against
// the spec's "visual test". It reads image files only to learn their size.
func Lint(p *domain.Proposal) []Finding {
	var out []Finding
	visuals := map[string]int{}
	for _, c := range p.Cards {
		h := cardHeight(c)
		share := h / screenPx
		switch {
		case share > overShare:
			out = append(out, Finding{c.Key, fmt.Sprintf("about %d%% of a screen: represent it better or split it (spec, step 6)", pct(share))})
		case share < thinShare:
			out = append(out, Finding{c.Key, fmt.Sprintf("about %d%% of a screen: merge it, or add the example that makes it concrete", pct(share))})
		}
		n := 0
		for _, it := range c.Items {
			if it.Image != nil || it.Diagram != nil || it.Video != nil || it.Interactive != nil {
				n++
			}
			for _, f := range visualFindings(it) {
				out = append(out, Finding{c.Key, f})
			}
		}
		if n > 2 {
			out = append(out, Finding{c.Key, fmt.Sprintf("%d visuals: one main visual, or two small ones", n)})
		}
		visuals[c.Key] = n
	}
	out = append(out, spokenFindings(p)...)
	for _, d := range p.Decks {
		with := 0
		for _, k := range d.Cards {
			if visuals[k] > 0 {
				with++
			}
		}
		if len(d.Cards) > 0 && with*2 > len(d.Cards) {
			out = append(out, Finding{d.Key, fmt.Sprintf("%d of %d cards carry a visual: more than half is almost certainly decorating (spec, \"The visual test\")", with, len(d.Cards))})
		}
	}
	return out
}

func pct(share float64) int { return int(math.Round(share * 100)) }

var (
	reEdge     = regexp.MustCompile(`(\w+)\s*(?:\[[^\]]*\]|\([^)]*\)|\{[^}]*\})?\s*-[-.=]*>(?:\|[^|]*\|)?\s*(\w+)`)
	reValues   = regexp.MustCompile(`(?m)^\s*(?:bar|line)\s*\[([^\]]*)\]`)
	reListItem = regexp.MustCompile(`^\s*(?:[-*]|\d+\.)\s`)
	reBlockSep = regexp.MustCompile(`\n\s*\n|\n(?:\s*(?:[-*]|\d+\.)\s)`)
	reMarkup   = regexp.MustCompile("[*_`]")
)

// visualFindings applies the visual test's mechanical parts to one item.
func visualFindings(it *domain.ProposedMedia) []string {
	var out []string
	if it.Image != nil {
		if words := len(strings.Fields(it.Image.Caption)); words < 6 {
			out = append(out, "picture caption should say what to notice in it, not only what it is")
		}
	}
	if it.Diagram == nil {
		return out
	}
	src := strings.TrimSpace(it.Diagram.Source)
	switch {
	case strings.HasPrefix(src, "timeline"):
		if n := len(timelineEntries(src)); n < 4 {
			out = append(out, fmt.Sprintf("timeline of %d entries: fewer than 4 dated steps read better as a sentence or list", n))
		}
	case strings.HasPrefix(src, "xychart"):
		if n := chartValues(src); n > 0 && n < 4 {
			out = append(out, fmt.Sprintf("chart of %d values: 3 numbers fit in a sentence", n))
		}
	case strings.HasPrefix(src, "graph"), strings.HasPrefix(src, "flowchart"):
		nodes, branches := flowShape(src)
		if nodes <= 3 && !branches {
			out = append(out, fmt.Sprintf("a straight flow of %d boxes is a sentence: a flow should branch or loop", nodes))
		}
	}
	return out
}

func timelineEntries(src string) []string {
	var out []string
	for _, ln := range strings.Split(src, "\n")[1:] {
		ln = strings.TrimSpace(ln)
		if ln == "" || strings.HasPrefix(ln, "title") || !strings.Contains(ln, ":") {
			continue
		}
		out = append(out, ln)
	}
	return out
}

func chartValues(src string) int {
	most := 0
	for _, m := range reValues.FindAllStringSubmatch(src, -1) {
		most = max(most, len(strings.Split(m[1], ",")))
	}
	return most
}

// flowShape counts a flow's boxes and whether any box has two ways in or out.
func flowShape(src string) (nodes int, branches bool) {
	in, out, seen := map[string]int{}, map[string]int{}, map[string]bool{}
	for _, m := range reEdge.FindAllStringSubmatch(src, -1) {
		out[m[1]]++
		in[m[2]]++
		seen[m[1]], seen[m[2]] = true, true
	}
	for n := range seen {
		if in[n] > 1 || out[n] > 1 {
			branches = true
		}
	}
	return len(seen), branches
}

// flowLevels is the longest chain of boxes, top to bottom.
func flowLevels(src string) int {
	next := map[string][]string{}
	for _, m := range reEdge.FindAllStringSubmatch(src, -1) {
		next[m[1]] = append(next[m[1]], m[2])
	}
	var depth func(n string, path map[string]bool) int
	depth = func(n string, path map[string]bool) int {
		if path[n] {
			return 0
		}
		path[n] = true
		defer delete(path, n)
		best := 0
		for _, x := range next[n] {
			best = max(best, depth(x, path))
		}
		return 1 + best
	}
	levels := 1
	for n := range next {
		levels = max(levels, depth(n, map[string]bool{}))
	}
	return levels
}

func wrapped(s string, perLine int) float64 {
	n := len([]rune(strings.TrimSpace(s)))
	return math.Max(1, math.Ceil(float64(n)/float64(perLine)))
}

// cardHeight estimates a card's content height on the reader, in pixels.
func cardHeight(c *domain.ProposedCard) float64 {
	h := pxBase
	for _, it := range c.Items {
		h += pxItem
		switch {
		case it.Text != "":
			for _, b := range reBlockSep.Split(strings.TrimSpace(it.Text), -1) {
				b = strings.TrimSpace(reMarkup.ReplaceAllString(b, ""))
				switch {
				case b == "":
				case strings.HasPrefix(b, "#"):
					h += pxHeading * wrapped(strings.TrimLeft(b, "# "), 22)
				default:
					perLine := 34
					if reListItem.MatchString(b) {
						perLine = 31
					}
					h += pxBlock + pxTextLine*wrapped(b, perLine)
				}
			}
		case it.Image != nil:
			h += pxImageScale*imageHeight(it.Image.File) + pxCaption*wrapped(it.Image.Caption+" "+it.Image.Credit, 48)
		case it.Diagram != nil:
			src := strings.TrimSpace(it.Diagram.Source)
			if it.Diagram.Caption != "" {
				h += pxCaption * wrapped(it.Diagram.Caption, 48)
			}
			switch {
			case strings.HasPrefix(src, "timeline"):
				for _, e := range timelineEntries(src) {
					for _, ev := range strings.Split(e, ":")[1:] {
						h += pxTimeline * wrapped(ev, 30)
					}
				}
			case strings.HasPrefix(src, "xychart"):
				h += pxChart
			default:
				h += pxGraphScale * math.Min(diagramMaxPx, float64(flowLevels(src))*graphLevelPx)
			}
		}
	}
	return h
}

// imageHeight is the picture's drawn height: full card width, at most 36vh.
// An unreadable file counts as a typical landscape photo.
func imageHeight(path string) float64 {
	f, err := os.Open(path)
	if err != nil {
		return 240
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil || cfg.Width == 0 {
		return 240
	}
	return math.Min(imageMaxPx, cardWidthPx*float64(cfg.Height)/float64(cfg.Width))
}

func printFindings(fs []Finding) {
	if len(fs) == 0 {
		fmt.Println("lint: every card fits a screen and every visual passes the test")
		return
	}
	fmt.Printf("lint: %d to look at\n", len(fs))
	for _, f := range fs {
		fmt.Printf("  %-28s %s\n", f.Where, f.What)
	}
}

// Spoken scripts (spec 0.6, "Spoken scripts"): once a deck has them, every
// card should; each about as long as reading the card; plain text for a voice.
const (
	spokenMinWords = 50
	spokenMaxWords = 220
)

var reSpokenMarkup = regexp.MustCompile("[*#`|<>]|\\[[^\\]]*\\]\\(")

func spokenFindings(p *domain.Proposal) []Finding {
	var out []Finding
	byKey := map[string]*domain.ProposedCard{}
	for _, c := range p.Cards {
		byKey[c.Key] = c
	}
	for _, d := range p.Decks {
		spoken := 0
		for _, k := range d.Cards {
			if c := byKey[k]; c != nil && strings.TrimSpace(c.Spoken) != "" {
				spoken++
			}
		}
		if spoken == 0 {
			continue
		}
		for _, k := range d.Cards {
			c := byKey[k]
			if c == nil {
				continue
			}
			words := len(strings.Fields(c.Spoken))
			switch {
			case words == 0:
				out = append(out, Finding{c.Key, "no spoken script, though others in deck " + d.Key + " have one: a listener would skip this card"})
			case words < spokenMinWords:
				out = append(out, Finding{c.Key, fmt.Sprintf("spoken script of %d words: say everything the card teaches", words)})
			case words > spokenMaxWords:
				out = append(out, Finding{c.Key, fmt.Sprintf("spoken script of %d words: about as long as reading the card (under %d)", words, spokenMaxWords)})
			}
			if words > 0 && reSpokenMarkup.MatchString(c.Spoken) {
				out = append(out, Finding{c.Key, "spoken script has Markdown or symbols: plain text for a voice"})
			}
		}
	}
	return out
}
