package service

import (
	"strconv"
	"strings"

	pb "rel/contracts/gen/go/rel/gateway/v1"
	kpb "rel/contracts/gen/go/rel/knowledge/v1"
)

// A deck opened from another deck's further reading carries the way back in
// its "from" param: the card it was opened from, and that deck's own way
// back, outermost first. Each step is deckID.card or deckID.card.trackID
// (card numbered from 1, as in the app's ?card=); steps are joined by
// commas. Ids contain neither dots nor commas.
//
// The trail keeps only the last TrailDepth steps, so following further
// reading from further reading never grows without bound; the oldest way
// back is dropped first.
const TrailDepth = 3

// trailStep is one deck on the way back.
type trailStep struct {
	deckID  string
	card    int // from 1
	trackID string
}

// parseTrail reads a "from" param. Malformed steps are skipped, so a bad link
// opens the deck without a way back rather than failing.
func parseTrail(from string) []trailStep {
	var out []trailStep
	for _, part := range strings.Split(from, ",") {
		f := strings.Split(part, ".")
		if len(f) < 2 || len(f) > 3 || f[0] == "" {
			continue
		}
		n, err := strconv.Atoi(f[1])
		if err != nil || n < 1 {
			continue
		}
		st := trailStep{deckID: f[0], card: n}
		if len(f) == 3 {
			st.trackID = f[2]
		}
		out = append(out, st)
	}
	if len(out) > TrailDepth {
		out = out[len(out)-TrailDepth:]
	}
	return out
}

func formatTrail(trail []trailStep) string {
	if len(trail) > TrailDepth {
		trail = trail[len(trail)-TrailDepth:]
	}
	parts := make([]string, len(trail))
	for i, st := range trail {
		parts[i] = st.deckID + "." + strconv.Itoa(st.card)
		if st.trackID != "" {
			parts[i] += "." + st.trackID
		}
	}
	return strings.Join(parts, ",")
}

// returnTo opens the last deck on the trail at the card it was left on, in
// its own track, with the rest of the trail as its way back.
func returnTo(trail []trailStep) *pb.Action {
	last := trail[len(trail)-1]
	params := withTrack(map[string]string{ParamDeckID: last.deckID, ParamCard: strconv.Itoa(last.card)}, last.trackID)
	if rest := formatTrail(trail[:len(trail)-1]); rest != "" {
		params[ParamFrom] = rest
	}
	return openScreen(ScreenDeck, params)
}

// backButton is the way back along the trail, labelled with the deck it
// returns to; nil when there is no trail.
func (c *catalogue) backButton(trail []trailStep) *pb.Button {
	if len(trail) == 0 {
		return nil
	}
	title := "the previous deck"
	if d, ok := c.decks[trail[len(trail)-1].deckID]; ok {
		title = d.GetTitle()
	}
	return &pb.Button{Label: title, Action: returnTo(trail)}
}

// withTrail adds the way back to params when there is one.
func withTrail(params map[string]string, trail []trailStep) map[string]string {
	if s := formatTrail(trail); s != "" {
		params[ParamFrom] = s
	}
	return params
}

// headline is a card's first heading, for the deck outline: the first line
// of its first text item that starts with #, without the #s. Cards are
// written to open with one (relify spec); empty when a card does not.
func headline(c *kpb.CardVersion) string {
	for _, m := range c.GetMediaItems() {
		md := m.GetText().GetMarkdown()
		if md == "" {
			continue
		}
		for _, line := range strings.Split(md, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if strings.HasPrefix(line, "#") {
				return strings.TrimSpace(strings.TrimLeft(line, "#"))
			}
			return ""
		}
	}
	return ""
}
