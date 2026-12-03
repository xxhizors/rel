# Relify spec

**Version 0.6.** The rules a model follows when it relifies sources into a proposal.

One living document while the rules are being refined: edit it in place, raise the version when the rules change, and record why under "Changes". Earlier versions are in git history. Every proposal records the version it was generated against (`spec_version`).

Terms come from [project.md](../../project.md). The proposal format is `research/domain` (YAML files in `research/proposals/` for now).

## Changes

**0.6** — decks can be listened to. A reader who can't look at the phone (walking, driving, cooking) listens to the deck instead, so a card can carry a **spoken script** (`spoken`): the same idea written to be heard. It becomes the card's narration in Knowledge, is reviewed with the card, and is what a voice records; see "Spoken scripts" below. Writing one is optional per proposal but, once a deck has them, every card in it should.

**0.5** — a visual must earn its place. Under 0.4, visuals were the default: about half of all cards carried a Mermaid chart or a photo, many repeating the text or only decorating (a photo of the building where something happened), and they were the slowest part of relifying: finding, licensing and checking pictures took more of a writer's time than reading sources, and tall charts overflowed cards that then had to be split and republished. So:

- **Text is the default.** A visual is added only when it passes "The visual test" below; otherwise the card has none.
- **Cheapest form first**: a bold number, a list (one `**label:** value` line per item for compared figures), a timeline, and only then a chart, flow or picture.
- **Fit is checked before publishing**: `relify -lint` estimates each card's height and flags visuals that fail the test, so a card is fitted while it is written, not after it is published.
- **Pictures come through one helper** (`go run ./cmd/commons`), which finds a Wikimedia Commons file, checks its licence, downloads it at phone width and prints its credit.

**0.4** — depth is never traded for fit. Compressing 0.2 cards to one screen each (0.3) silently dropped facts, names and quotes, which is the surface knowledge REL exists to avoid. So:

- **Fitting a screen never removes a fact.** A card that overflows becomes a better visual, two cards, or, past a sitting, a track of parts.
- **Relifying is now a defined process** ("The process" below), and a deck must form a natural learning path that explains its concept completely, with no gaps a newcomer would fall into: inventory the source, group into ideas, order them as a learning path, check for gaps, choose the representation, fit without cutting, check coverage, account for anything left out. Reworking existing cards follows the same steps.
- **Deck size is time, not a card count**: with cards of about a minute, a 10–15 minute deck is roughly 8–14 cards (0.3 still said 5–8).

**0.3** — cards are read one per screen on a phone, tapping through, so:

- **A card fills about one phone screen**: full, but scrolling little if at all. Text is shorter; visuals carry the rest.
- **Show before telling**: a visual replaces text wherever it carries the point (timeline, chart, flow, picture), instead of illustrating text that already says it.
- **At most 3 questions on the finish screen**, so a deck has one synthesis check, two at most.
- **Proposals have the card's shape**: items of any media type (text, image, video, audio, interactive, diagram) in any order. Files brought in from elsewhere carry a credit.

**0.2** — learned from the first proposal (`frontend-stack`) and the model changes it led to:

- **Depth is never cut to fit a deck.** A subject that needs more than one sitting becomes a track of parts.
- **Tracks nest and follow the order rule**: steps are decks or tracks, and the order must respect `requires` (0.1 required each deck to require the one before).
- **Checks belong to cards or decks**: recall checks on cards, synthesis checks on decks (0.1 said nothing about where checks go).
- **Diagrams are drawn for phones**: top to bottom.

## The process

Relifying follows these steps, in order. The rules they protect: **REL never gives surface knowledge**, and **a deck explains its concept completely, as a natural learning path**. Short cards are a way of presenting depth, never a reason to have less of it. Depth is kept by **better representation, more cards, or splitting into a track**, and never by cutting.

1. **Inventory the source.** Before writing a card, list what the source teaches: every fact, number, name, date, quote, attribution, caveat and worked example that matters to the subject, each with its locator. This list is the depth the proposal must carry. (Leave out only what is off the subject; say so in step 8.)
2. **Group into ideas.** One idea per card. Each inventory item belongs to exactly one card (a fact a later card needs is repeated in it, but has one home).
3. **Order them as a learning path.** Sequence the cards the way a good teacher would explain the subject to a newcomer, not the way the source happens to be organised:
   - start from what the reader already knows, and from why the question matters;
   - **every term and idea is explained before a card relies on it**; a card only builds on cards before it, or on decks the deck requires;
   - the concrete comes before the abstract, the mechanism before the history of who found it, and the established before the new;
   - each card answers a question the previous one raised, so the deck reads as one line of thought, ending with what it all adds up to (and what is still open).
4. **Check for gaps.** Read the ordered cards as a newcomer: list every term, symbol, step or background idea a card uses but no earlier card (or required deck) explains, such as "complex number" in a deck about the Riemann hypothesis. Each gap gets a card, a line in the card that uses it, or a `requires` relation to a deck that explains it. A concept explained with gaps is surface knowledge too.
5. **Choose the representation.** For each card, start from text and add a visual only if it passes "The visual test" (below). Then pick the cheapest form that carries the idea, in this order: a **bold number** or short list in the text (one `**label:** value` line per item for compared figures; Markdown tables are not in the allowlist); a **timeline**; a **chart** or **flow**; a **picture**. A visual carries its facts in its labels, alt text or caption, so they are not lost from the text, and the text then leaves them out (never both).
6. **Fit each card to one screen without cutting.** If a card overflows, in this order:
   1. **represent it better**: drop a visual that fails the test, turn a chart of a few numbers into a sentence or a short list, merge repeated words, tighten phrasing (wording, never content);
   2. **split it into two cards**, each one idea, each with its own `##` question;
   3. **split the deck**: when the cards no longer fit 10–15 minutes, the deck becomes a **track of parts** (see "Depth and tracks").
   Removing an inventory item is never one of the options. Run `go run ./cmd/relify -proposal <file> -lint` while writing: it estimates every card's height on a phone and lists cards over a screen, so fitting happens before publishing, not in a second pass.
7. **Check coverage.** Walk the inventory: every item is in a card (text, visual, alt text or caption), and, when the deck has spoken scripts, in the card's spoken script too: a listener must not get less than a reader. An item with no home goes back to step 2. A split or a new card goes back through steps 3 and 4.
8. **Account for what is left out.** Anything deliberately not carried (off the subject, unverifiable, contradicted by a better source) is listed in the proposal's header comment with the reason, so the reviewer sees what was dropped and can disagree.

**Reworking existing cards** (re-sizing for a new layout, re-representing, splitting) is the same process with the old cards as the source: their facts are the inventory, step 4 looks for gaps they left, and step 7 compares the new deck against them.

## Cards

- **One idea per card, sized to fill about one phone screen** (a 390 × 844 screen, below the reader's header): the `##` question, **roughly 80–150 words**, and **one main visual**, or two small ones. A card that needs more is two cards, never a shorter card: **fitting the screen never removes a fact**, a name, a number, a quote or an attribution that the idea needs. A card with much less leaves the screen empty, so merge it or add the example that makes the idea concrete. Pictures and diagrams are shown at most about 40% of the screen high.
- **Open with a `##` question** the card answers ("Why does React ask for a key on every list item?"). The question gives the reader a reason to read the card; the rest of the card answers it.
- **Explain in plain words first**, then name the term. Define every term the first time it appears in a deck.
- **End with something concrete**: a worked example, a code snippet, or `**In REL:**` pointing at the exact file or behaviour in the reader's own context.
- **Short items.** Each text item makes one point in **at most about 60 words**; prefer a short list over a paragraph when the point has parts.
- **Show only what text can't.** Text is the default; a visual must pass "The visual test" below, and then replaces the words it carries:
  - **timeline** (Mermaid `timeline`, drawn compactly by the app) for 4 or more dated steps;
  - **chart** (Mermaid `xychart-beta` bars, or `pie`) for 4 or more numbers compared, or a trend;
  - **flow** (Mermaid `graph TD`) for a mechanism that branches or loops;
  - **picture** (an `image` item): a map that answers "where", or a look that is itself the knowledge.
  Never add a visual that only decorates, or one that repeats the text next to it.
- **Concrete before abstract**: open the answer with an example, a number, a person or a scene, then generalise.
- **Restricted Markdown only** (the Knowledge allowlist): paragraphs, `##`/`###`, emphasis, inline and fenced code, lists at most two deep, blockquotes, http(s) links. No HTML, no images inside text. JSX and tags always go inside backticks or code blocks.
- **Media items** have the shape of a Knowledge card's items: exactly one of `text`, `image`, `video`, `audio`, `interactive` or `diagram` per item, any number of items, in any order. A file brought in (`image`, `video`, `audio`, `interactive`) names its `file` (a local path, e.g. `content/images/<deck>/<name>.png`; `content/` is kept out of git, and readers get files from Knowledge's asset store) and its text equivalent (`alt`, `transcript` or `description`), and a **`credit`**: who made it and its licence (e.g. `"Wikimedia Commons, public domain"`, `"REL, CC BY 4.0"` for pictures drawn for REL). Use only files whose licence allows reuse, and say so in the credit.
- **Diagrams** in Mermaid when structure is the point (flows, layers, sequences), always with alt text that says what the diagram shows. **Draw flows top to bottom** (`graph TD`): phones are narrow, and a left-to-right flow of more than three boxes does not fit. Keep labels short.
- **Cite every card**: at least one source with a locator (a section, page, or file path). Only claim what the cited sources support.
- **At most one recall check per card**, and only for an idea worth recalling days later: a question about *why* or *how*, answered in one or two sentences. The check travels with the card into every deck that reuses it, so it must make sense outside any one deck.
- **Reuse before you write**: if an existing or proposed card already answers the question, reuse it in the new deck instead of writing a near-duplicate. A reused card brings its check with it; do not repeat that question on the deck.

## Spoken scripts

A card's `spoken` field is the card written to be heard, read by a voice when the deck is listened to. The listener has no screen, so:

- **Everything the card teaches, said.** The same facts, names, numbers, quotes and attributions as the card, including what its visual shows. A listener must not get less than a reader.
- **Open with the card's question**, said as a question, then answer it.
- **Say the sources** where the card names them: "the BBC reported", "according to Anthropic's engineering blog". Citations the reader would open are not read out.
- **Describe a visual in sentences**: a flow as its steps ("the model replies; if it asks for a tool, the harness runs it and sends back the result, and the loop starts again"), a chart as its comparison ("Hanoi gets the most rain in August, Huế in October"), a timeline as dates in order.
- **Write for the ear**: short sentences; numbers as people say them ("about twelve thousand", "nineteen ninety-four"); no symbols, abbreviations or Markdown; spell out an acronym the first time ("A-P-I, an application programming interface"). Plain text only.
- **About as long as reading the card**: roughly 80–200 words, under a minute and a half at a calm pace.
- **The end-of-deck questions are not in it**: checks stay on the finish screen (recording them, with a pause to answer, is planned).

The recording is made from the spoken script after the card is published (`go run ./cmd/narrate`); it is not reviewed separately, because it says exactly the reviewed words.

## The visual test

A visual earns its place only when it shows something text can't show as quickly. It must be one of:

1. **Quantities compared, or a trend**: at least 4 values. Three numbers fit in a sentence ("PP 134, PSOE 116, Vox 52").
2. **A sequence**: at least 4 dated steps, as a timeline. Fewer is a sentence or a list.
3. **A structure that branches or loops**: a flow with a fork, a merge or a cycle. A straight line of three boxes is a sentence.
4. **A place**: a map that answers "where" for an idea that depends on it (a strait, a border, a route).
5. **A look that is the knowledge**: what the reader should be able to recognise or picture, such as karst towers rising from the sea, or the style of a temple. A photo of a building where something happened, a portrait of someone named, or a scene "for atmosphere" is decoration.

And it must pass two checks:

- **Not redundant**: if the text already says everything the visual shows, drop one of them.
- **Says what to notice**: a picture's caption tells the reader what to see in it ("the limestone towers are the karst described above"), not just what it is.

Budget, not quota: most cards have no visual, and a deck where more than half the cards carry one is almost certainly decorating. A Mermaid chart takes about 340px of the 590px a card has, so it leaves room for only about 60 words beside it; a photo, about 240–300px.

## Decks

- **10–15 minutes**, finished in one sitting. With cards sized to one screen (about a minute each) that is **roughly 8–14 cards**; past that, the deck is a track of parts, not a deck with less in it.
- **Ordered** so each card builds only on cards before it (or on decks the deck requires).
- **The finish screen asks at most 3 questions**: the deck's synthesis checks first, then card checks spread across the deck (the rest stay for spaced reminders later). So write **one synthesis check**, two at most: questions that connect several of the deck's cards ("You press Next card. What happens, in React terms?"). A question about one card's idea belongs on that card.
- **Tags** from the reviewed tag list; propose a new tag only when no existing tag fits.

## Depth and tracks

- **Never cut depth to fit a deck.** Size limits are about one sitting, not about how deep a subject goes. When a subject needs more than about 15 minutes, split it into **parts**: several decks, each standing as a sitting of its own, collected in a **track** (a series), titled for the subject ("Replication") with decks in reading order.
- **Split at natural seams**: each part should end at a point where stopping feels complete, and the next part should open by building on it, not by repeating it.
- **Tracks nest.** A track's steps are decks or other tracks, so a learning path can contain series ("Learn the REL frontend": Overview → React and Next.js (2 parts) → Protobuf → Server-driven UI → Styling and testing (2 parts)).
- **Order respects `requires`.** Flattened to its decks, a track never puts a deck before a deck it requires. Steps need no relation to the step before them; beyond the rule, choose the order a learner would want.
- A track never contains itself (directly or through other tracks) and never reaches the same deck twice.

## Relations

- `card requires card` only where a card genuinely cannot be understood without the other.
- `deck requires deck` when a deck's cards depend on another deck's cards; list every such deck.
- Within a series, each part normally requires the part before it; say so with a relation when it is true, not by default.

## Provenance

- Everything a model generates is marked `Generation.Auto = true` with the model, spec version and proposal id. Readers do not see it; reviewers do.
- Proposals only ever become **drafts**. People review and publish them through the normal flow.

## Open

- **Cover images:** propose one illustration per deck (a simple motif for the subject, upper part of a 4:5 image, no text: the app sets the title over the lower part). Today covers are drawn by hand (`content/covers/`, local only, not in git) and set with `cmd/covers`.
