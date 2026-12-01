# Relify spec

**Version 0.2.** The rules a model follows when it relifies sources into a proposal.

One living document while the rules are being refined: edit it in place, raise the version when the rules change, and record why under "Changes". Earlier versions are in git history. Every proposal records the version it was generated against (`spec_version`).

Terms come from [project.md](../../project.md). The proposal format is `research/domain` (YAML files in `research/proposals/` for now).

## Changes

**0.2** — learned from the first proposal (`frontend-stack`) and the model changes it led to:

- **Depth is never cut to fit a deck.** A subject that needs more than one sitting becomes a track of parts.
- **Tracks nest and follow the order rule**: steps are decks or tracks, and the order must respect `requires` (0.1 required each deck to require the one before).
- **Checks belong to cards or decks**: recall checks on cards, synthesis checks on decks (0.1 said nothing about where checks go).
- **Diagrams are drawn for phones**: top to bottom.

## Cards

- **One idea per card**, readable in **1–2 minutes**: roughly 120–300 words, plus at most one diagram.
- **Open with a `##` question** the card answers ("Why does React ask for a key on every list item?"). The question gives the reader a reason to read the card; the rest of the card answers it.
- **Explain in plain words first**, then name the term. Define every term the first time it appears in a deck.
- **End with something concrete**: a worked example, a code snippet, or `**In REL:**` pointing at the exact file or behaviour in the reader's own context.
- **Restricted Markdown only** (the Knowledge allowlist): paragraphs, `##`/`###`, emphasis, inline and fenced code, lists at most two deep, blockquotes, http(s) links. No HTML, no images inside text. JSX and tags always go inside backticks or code blocks.
- **Diagrams** in Mermaid when structure is the point (flows, layers, sequences), always with alt text that says what the diagram shows. **Draw flows top to bottom** (`graph TD`): phones are narrow, and a left-to-right flow of more than three boxes does not fit. Keep labels short.
- **Cite every card**: at least one source with a locator (a section, page, or file path). Only claim what the cited sources support.
- **At most one recall check per card**, and only for an idea worth recalling days later: a question about *why* or *how*, answered in one or two sentences. The check travels with the card into every deck that reuses it, so it must make sense outside any one deck.
- **Reuse before you write**: if an existing or proposed card already answers the question, reuse it in the new deck instead of writing a near-duplicate. A reused card brings its check with it; do not repeat that question on the deck.

## Decks

- **5–8 cards**, aimed at 10–15 minutes, finished in one sitting.
- **Ordered** so each card builds only on cards before it (or on decks the deck requires).
- **1–2 synthesis checks** at most: questions that connect several of the deck's cards ("You press Next card. What happens, in React terms?"). A question about one card's idea belongs on that card.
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

- **Cover images:** propose one illustration per deck (a simple motif for the subject, upper part of a 4:5 image, no text: the app sets the title over the lower part). Today covers are drawn by hand (`content/covers/`) and set with `cmd/covers`.
