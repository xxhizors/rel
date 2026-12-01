# Relify spec 0.1

The rules a model follows when it relifies sources into a proposal. Every proposal records the spec version it was generated against (`spec_version`), so reviewers know which rules applied and the rules can improve without guessing what older proposals followed.

Terms come from [project.md](../../project.md). The proposal format is `research/domain` (YAML files in `research/proposals/` for now).

## Cards

- **One idea per card**, readable in **1–2 minutes**: roughly 120–300 words, plus at most one diagram.
- **Open with a `##` question** the card answers ("Why does React ask for a key on every list item?"). The question gives the reader a reason to read the card; the rest of the card answers it.
- **Explain in plain words first**, then name the term. Define every term the first time it appears in a deck.
- **End with something concrete**: a worked example, a code snippet, or `**In REL:**` pointing at the exact file or behaviour in the reader's own context.
- **Restricted Markdown only** (the Knowledge allowlist): paragraphs, `##`/`###`, emphasis, inline and fenced code, lists at most two deep, blockquotes, http(s) links. No HTML, no images inside text. JSX and tags always go inside backticks or code blocks.
- **Diagrams** in Mermaid when structure is the point (flows, layers, sequences), always with alt text that says what the diagram shows.
- **Cite every card**: at least one source with a locator (a section, page, or file path). Only claim what the cited sources support.
- **Reuse before you write**: if an existing or proposed card already answers the question, reuse it in the new deck instead of writing a near-duplicate.

## Decks

- **5–8 cards**, aimed at 10–15 minutes, finished in one sitting.
- **Ordered** so each card builds only on cards before it (or on decks the deck requires).
- **2–3 checks** at the end: questions about *why* and *how*, not recall of wording. Answers are one or two sentences.
- **Tags** from the reviewed tag list; propose a new tag only when no existing tag fits.

## Relations

- `card requires card` only where a card genuinely cannot be understood without the other.
- `deck requires deck` when a deck's cards depend on another deck's cards; list every such deck.
- Tracks only along `requires` chains: each deck in a track requires the one before it.

## Provenance

- Everything a model generates is marked `Generation.Auto = true` with the model, spec version and proposal id. Readers do not see it; reviewers do.
- Proposals only ever become **drafts**. People review and publish them through the normal flow.

## Open for 0.2 (learned from the frontend-stack proposal)

- **Never cut depth to fit a deck** (decided): when a subject needs more than about 15 minutes, propose a track of parts (a series), each part a deck of its own. Tracks nest, so a path can contain series.

- **Diagrams for phones:** draw flows top to bottom (`graph TD`). A five-box left-to-right flow does not fit a phone; the reader keeps it legible by scrolling sideways, which is a fallback, not a design.
- **Card checks:** 0.1 says nothing about where checks go. While this proposal was written, Knowledge gained card checks, and its recall questions moved onto cards. Make it a rule: at most one recall check per card, for ideas worth recalling days later; deck checks only for questions that connect several cards.
