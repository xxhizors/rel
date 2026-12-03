# REL — Read, Evaluate, Learn

> Living document, updated as the idea is discussed. History is in git.

---

## Vision

Build a learning medium in the gap between long-form and reels: **short, human-verified cards**, **connected into a graph** so they add up to real depth. A card takes 1–2 minutes and carries one idea. Cards are grouped into **decks** of about 10–15 minutes: the smallest thing that stands on its own and gives the satisfaction of finishing something meaningful, without being so heavy that people quit. **Tracks** of decks take a learner from not knowing to understanding, one sitting at a time. Depth is never cut to fit a deck: a subject that needs more becomes a track of parts.

The product is not a format or an app. It is a **growing library of verified, connected knowledge**, with incentives designed so that learning, not attention, is what gets rewarded. No single medium is the core: a card uses whatever mix of text, visuals, audio, video or interaction best conveys its idea. Web, email, audio, courses and creator tools are all just ways of presenting the same graph.

**One line:** small effort per card, real depth over time, and a format that ends rather than one that keeps you scrolling.

---

## Ubiquitous language

The shared vocabulary for REL. Use these terms, and only these, in conversation, docs and code. When a term changes, update it here first.

**Not used:** unit, path, topic, entity. Use card, deck, tag instead. A recall question is a **check**, never a "card".

### Content

| Term | Definition | Notes |
|---|---|---|
| **Card** | The smallest reusable unit of knowledge: **multimedia content** (one or more media items) that conveys one idea in about **1–2 minutes**. | No fixed internal structure. Does **not** have to stand alone; it may rely on the cards before it in a deck. Exists on its own in the graph and is not owned by a deck. **Versioned.** |
| **Media item** | One piece of content inside a card: text, image/diagram, video, audio, or interactive. | A card is made of one or more media items. |
| **Estimated time** | How long a reader is expected to spend on a card or a deck, across all its media (not only text). A deck's estimated time is the sum of its cards'. | Each kind of media item estimates its own time (text by words, video by duration, image or diagram a moment to look); the creator can override a card's estimate. Shown to readers, e.g. "9 min". |
| **Media asset** | A heavy media file (image, audio, video, interactive) stored once and referenced by media items. | Never changes; replacing a file creates a new asset. Reused across card versions. The text equivalent lives on the media item, not the asset. |
| **Tag** | A label from a **fixed, consistent, reviewed list** (e.g. `consistency-models`). Cards and decks can each carry many tags. | Powers tag pages, RSS per tag and filtering. New tags are added only through review. |
| **Deck** | An **ordered** sequence of cards that takes about **10–15 minutes** (roughly 5–10 cards) and is finished in one sitting. | **The smallest unit that stands on its own**: meaningful enough to feel worth it, light enough to finish. Curated by a human. Different decks can explain the same subject (share tags) in different ways. Inherits its cards' tags as suggestions; the author makes the final choice. **Versioned.** |
| **Track** | A saved, named, ordered sequence of **steps**, each a deck or another track. Tracks nest, so one concept covers multi-part subjects and long paths (e.g. "Distributed systems: Intro → Replication (3 parts) → Consensus (2 parts)"). | Spread over several sittings. Its order must respect `requires`: a deck never comes before a deck it requires. Progress is per deck; a track's progress is computed from its decks. |
| **Series** | A track whose steps are decks on one subject, read as Part 1, Part 2, … | Not a separate concept: what a subject too big for one deck becomes. |
| **Card reuse** | One card included in many decks, and so in many tracks. | An **authoring** idea: write once, use everywhere. No effect on learner progress. |
| **Version** | An immutable snapshot of a card or a deck. Edits create a new version. | Decks are finished in one sitting, so outdated deck versions mid-progress are not handled for now. |
| **Draft** | A version still being worked on: the card, deck or track in progress. May be incomplete. | Only the author edits it. Becomes **in review** on submit, **published** when approved, or goes back to draft when rejected. |
| **Validation** | The automated check that a draft is ready for review (structure, order, cycles, tags, uploaded media, track steps). | Run by the author as an action before submitting; Submit runs it again and refuses on errors. Not the same as **review**, which is the human check against the review standard. |

### Graph

| Term | Definition | Notes |
|---|---|---|
| **Relation** | A directed, typed link between two cards or two decks, read as a sentence: *From* <type> *To* (e.g. "B requires A"). Can carry **relation data**: properties whose allowed keys are set by the type (e.g. a reason). | Optional: authors add one only for a real connection; deck order is the main thing they write. Reviewed as part of the submission that adds it. |
| **Relation type** | The meaning of a relation. A closed list; each type defines which nodes it may connect, whether it sets reading order, whether it must stay acyclic, and which data keys it allows. | New types are added in one place, by code change. Today: requires, follows, updates, contradicts, and **see also** (a card's further reading: a deck to read next for more). |
| **Knowledge graph** | All cards and decks plus all relations between them. | The core asset. Decks and tracks are views over it. |

**Relation types (draft):**

| Type | Meaning | Connects | Rules | Data |
|---|---|---|---|---|
| **requires** | B requires A: A must be understood before B | card → card, deck → deck | Sets reading order; no cycles | — |
| **follows** | B follows A: B is the next development after A in a story | card → card | — | — |
| **updates** | B updates A: B revises A | card → card | — | `reason` (required) |
| **contradicts** | B contradicts A: B corrects A | card → card | — | `reason` (required), `source` |

### Learner activity

| Term | Definition | Notes |
|---|---|---|
| **Card completion** | A learner completes a card in a deck by acting to move forward from it (going to the next card). | Per learner, per deck. On the last card, the forward action is **Finish deck**. Jumping ahead does not complete skipped cards. Going back never undoes completion. |
| **Deck progress** | For one learner and one deck: which cards in that deck they have completed. | A card completed in deck A is shown again, not yet complete, in deck B; the learner may come to B much later. |
| **Track progress** | For one learner and one track: their progress on the track's decks, added up. | |
| **Read / in progress / unread** | A deck is **read** once the learner has finished it (Finish deck), **in progress** while a reading is open (it resumes where they left off), otherwise **unread**. A track is read when all its decks are. | Reading a deck again keeps it read. Until accounts, the learner is one device (an anonymous reader id). |
| **Check** | One optional question with a hidden answer. A **card check** recalls that card's idea; a **deck check** connects several of the deck's cards. | Card checks travel with the card into every deck that reuses it. All of a deck's checks (its cards' checks in reading order, then its own) are offered at **Finish deck**, and again days later as spaced checks. |
| **Recall** | A learner answering a check correctly, usually days after reading the material. | Drives outcome metrics, creator ranking and creator pay. |
| **Time on card** | How long a learner spent on a card before completing it. | Recorded quietly as a quality signal. Never blocks the learner. |

### Rules

- **Order respects** `requires`**.** Within a deck, a card never comes before a card it requires.
- **A new version keeps the same idea.** Wording, examples and media can change between versions; if the idea itself changes, it is a new card. This is why relations attach to cards, not versions.
- **Tracks respect relations.** Flattened to its decks, a track never puts a deck before one it requires. Beyond that the order is the author's, checked in review. A track never contains itself, directly or through other tracks, and never reaches the same deck twice.
- **Everything is reviewed before publishing.** Cards, decks and tracks are versioned and reviewed. Relations are reviewed as part of the submission that adds them.
- **Progress is per deck, per learner.** Card reuse does not carry progress between decks.
- **Completion ≠ recall.** Moving forward completes a card (drives progress bars); only a passed check counts as recall (drives outcomes and pay). Keeps progress free of quizzes while outcomes stay measurable.
- **Checks are offered at the end of a deck**, always optional, and again days later. A card owns the checks that recall its idea (so they are written once and reused with the card); a deck owns only checks that connect its cards.
- **Single-card decks are allowed.** Deck size (10–15 minutes) is a target, not a minimum.
- **No core medium.** Text is not required; each card uses whatever media best convey its idea.
- **Sizes are targets, not limits.** Card (1–2 min) and deck (10–15 min) sizes are starting points, tuned for everyone using learner data such as time on card and where learners drop off.
- **Decks pin card versions.** A deck version points to the exact card versions it was reviewed with. When a card gets a new version, the deck author is notified and can publish a new deck version.
- **Learners stay on the version they started.** An in-progress deck stays on its started version until finished; new starts and re-reads get the latest version.
- **Relations between decks are authored.** Authors set them; the system checks them against relations between cards.
- **Closure is a warning, not a block.** If a card in a deck requires a card that is neither in the deck nor in a `requires`-related deck, the author is warned.
- **A deck is complete when the learner presses Finish deck.** Which cards were completed is recorded either way.
- **Non-text media items carry a text equivalent.** Every image, audio, video or interactive item has a required short transcript, caption or alt text. Text is still not required as content.

### Research (relifying content)

| Term | Definition | Notes |
|---|---|---|
| **Relify** (verb) | Turn raw content into REL cards, decks and relations: verified, connected knowledge for later consumption. | AI proposes; a person edits, evaluates and verifies. AI output only ever becomes drafts. |
| **Source** | Raw input to relify: pasted text, markdown, or a URL (first); files and video/audio transcripts later. | Records attribution and licence. |
| **Relify job** | One run of relifying a set of sources. Runs in the background. | queued → running → ready or failed. |
| **Relify spec** | The versioned rules the AI generates against: the card and deck format and its constraints (one idea, 1–2 minutes, factual openings, worked example, text equivalents…). **Depth is never cut to fit:** a card sized to a screen keeps every fact its idea needs, using a better visual, more cards, or a track of parts, and relify checks that coverage before it proposes anything (spec, "The process"). | Starts as rules written for the AI; improves as the rules get clearer. Each proposal records the spec version and model used. |
| **Proposal** | A relify job's output: proposed cards, decks, relations, checks and suggested tags. | Each item is accepted, edited or discarded by the creator; accepted items become drafts in Knowledge. |
| **Citation** | A link from a card's content to a location in a source. | Makes "primary source per claim" checkable and lets changed sources flag cards as possibly stale. |
| **Question** | A reader's doubt about one card, asked while reading. REL records it and helps the reader take it, with the card's text, to their own AI app; REL does not answer it. | Where readers get stuck is the strongest signal for improving a deck: recurring questions become better cards. No reader identity until accounts. |
| **Evaluation** | AI advice on a draft or proposal item, against the relify spec and the review standard. | Advisory only; never decides. |

### Parked

- **Computed decks:** decks generated from the graph (a target card plus everything it requires).
- **Subtopics.**
- **Workspaces:** separate spaces of knowledge (one public, one per organisation) for the B2B direction. To be added later; the domain is single-space for now.

### Under discussion

_Deferred until implementation; none of these change the core model._

- **Track progress formula.** Decks completed / decks in track, or weighted by cards?
- **Already-seen cards.** In deck B, should a card completed in deck A be marked "seen before" (and maybe used as a spaced-review moment)?
- **Hooks.** Should a deck open with a "why should I care" question, or is that dropped?
- **Review standard.** Cards have no fixed template, so a written review standard for cards and decks has to keep out padding, teasers and cliffhangers.
- **Card ownership.** Who can edit a card that other authors' decks reuse?

---

## The problem

Learning today forces a choice between two bad options: long-form that asks too much before paying back, and short-form that pays back instantly but leaves nothing behind.

| | Long-form (videos, blogs, courses) | Short-form (reels, shorts, threads) | The gap (REL) |
|---|---|---|---|
| **Effort before you get value** | High: 20–60 min | Seconds | Low per card |
| **Depth** | High | Low: half-knowledge | Builds up across cards |
| **Completion** | Poor; most people drop off | High, but nothing is retained | Decks are short and finishable |
| **Structure** | One creator's sequence | None; driven by an algorithm | A graph of prerequisites |
| **Optimised for** | Watch time and views | Attention and scrolling | Learning outcomes |

The real issue isn't attention span. People still binge 3-hour podcasts. Long-form gives nothing back until you've invested a lot of time, with no promise you'll get there; reels give an instant hit that leaves nothing. Both are shaped by platforms that earn more when you watch longer, not when you learn more.

**The trap to avoid is the illusion of learning.** Content that's easy to follow feels like learning and is forgotten within days. Short content falls into the same trap as reels unless the format offers recall, spacing and connection to those who want them.

---

## How it works

Humans make **verified cards**, the cards are **linked into a graph**, and the graph is presented as **decks, tracks and output formats**.

The format supports the principles of real learning for learners who want more:

- **Retrieval practice:** optional checks at the end of each deck.
- **Spacing:** checks from earlier decks come back days later, optional and short.
- **Connection:** "builds on" and "leads to" come from the graph.
- **Concrete examples:** each concept comes with a worked example, in the same card or the next one.
- **Application:** an "apply it" scenario at the end of each deck (proposed).

**News as hooks:** a thin layer of current events links into decks (e.g. "Postgres 18 shipped async I/O; here's a 10-minute deck on why it matters"). This gives learners a reason to come back today, and the graph gives them depth.

**Outputs:** web pages, RSS per tag, email; later audio and creator tools.

---

## How it differs from existing products

No existing product combines all three: **human-verified cards, a connected prerequisite graph, and incentives tied to learning outcomes.** Each existing product has one or two of these.

| Product | What it does well | Where it falls short | How REL differs |
|---|---|---|---|
| YouTube, blogs | Depth, huge variety | Long; no structure across creators; rewards views | Cards take 1–2 min, decks 10–15 min; tracks span creators |
| Reels, shorts | Instant and easy to start | Half-knowledge, distracting, nothing retained | Optional recall and spacing; cards connect |
| Inshorts, news aggregators | Short and fast | News, not learning; no continuity; engagement creep | Evergreen concepts; news is only a way in |
| Blinkist, Headway | Human-written distillations, audio | Book-shaped; each summary stands alone; no graph | Concept-level cards connected across sources |
| Brilliant, Imprint | Structured, visual, interactive | Closed catalogue; expensive to produce; STEM-heavy | Any medium, chosen per card; open to creators later |
| ByteByteGo and similar | Short visual technical explainers | One creator; no decks or recall | Prerequisite decks, with optional checks |
| Duolingo | Habit, completion, spaced repetition | Languages only; leans on streak anxiety | Same learning science, no anxiety-based gamification |
| Coursera, Udemy | Complete courses, certificates | Hours long; most learners drop off | Decks of 10–15 minutes; each deck is a win |
| AI tutors (ChatGPT, NotebookLM, Perplexity) | On demand, free, personal | Answer only what you ask; unverified; no structure | Verified; shows you what you didn't know to ask, in order |
| Substack, Medium | Creator tools and payments | Long posts; payment tied to subscriptions or reads | Creators paid for completion and recall |

**What's distinctive is the combination:**

- **Human verification as a published standard**, not just "written by a person".
- **A shared graph** that grows more valuable with every card, even across creators.
- **Built for completion:** decks are short, progress is visible.
- **Rewarding outcomes, not attention:** the platform measures what people remember, not how long they watch.

---

## Where it works and where it doesn't

It fits best as a **structured, verified layer underneath other media**, not as a replacement for them. It struggles where speed, entertainment or conversation is the point.

### Works well with

| Combines with | How | Why it works |
|---|---|---|
| AI (drafting, structuring, suggesting links) | AI drafts, splits long content into cards, proposes relations and checks; a human verifies | Speeds up production without weakening the human-verification moat |
| Long-form (videos, books, talks) | Cards link out to the best long-form source under "Go deeper"; creators turn their long content into decks | Makes long-form approachable rather than competing with it |
| News | Current events used as hooks into decks | Solves the "why come back today" problem learning apps have |
| Audio and podcasts | Audio cards, or decks read aloud where cards have text | Fits commutes and the gym |
| Spaced-repetition tools (Anki-style) | Checks exported or scheduled | Proven learning science; retention you can measure |
| Teams and companies (B2B) | Onboarding decks, internal knowledge graphs | Companies pay for outcomes such as faster ramp-up |
| Communities (cohorts, discussion per card) | Threads attached to cards, not an open feed | Adds discussion without turning into doomscrolling |

### Doesn't work well with

| Area | Why it struggles |
|---|---|
| Ad-supported revenue | Ads reward attention; this product deliberately uses less of it |
| Breaking news and speed | Human verification is slow; aggregators and X will always be first |
| Entertainment-first content | Decks are built to end; reels win on pure entertainment |
| Hands-on skills (cooking, sports, physical crafts) | Video cards make these possible, but they are expensive to produce and verify, and can't replace practice |
| Very broad catalogue early on | Production time limits coverage; a thin graph across many subjects has no depth |
| Streak-anxiety gamification | Raises retention but brings back the pressure the product rejects |
| Fully open user-generated content (UGC) without review | Quality and verification collapse; clickbait returns |

---

## Risks

- **Production effort.** Per-card and per-deck effort needs estimating; multimedia (video, interactive) costs more per minute than text.
- **Completion stays hard.** Short decks help, but most learning products lose most learners.
- **The graph's value comes late.** It only shows after about 100–200 cards; before that it looks like a blog.
- **Tag sprawl.** Without regular review, the tag list drifts (duplicates, synonyms, one-off labels) and the graph decays.
- **A crowded category.** "Bite-sized learning" is a common pitch, so the difference has to show within the first deck.

---

## Future: a creator platform

A creator platform is the natural endgame, but only if creators are **paid for what people learn, not for attention**. The format gets you in the door; the incentives and the shared graph are what last.

### What the moat actually is

A format alone gets copied within months; Twitter threads, Medium posts and carousels all were. These are harder to copy:

| Moat | Why it's hard to copy |
|---|---|
| Paying for learning outcomes | Incumbents can't switch without breaking their ad business |
| A shared graph across creators | Every new card links into existing decks; a competitor would have to rebuild all of it |
| Completion and recall data | Shows which explanation of a concept actually leads to learning |
| A verification brand | Trust takes years to build |

### Incentives that resist clickbait

Every creator platform drifts toward clickbait because creators optimise for whatever the platform rewards. The design has to reward the right thing from day one:

- **Rank and pay by outcomes:** completion rate, recall days later, and whether learners continue to the next deck. Views and time spent count for nothing.
- **Learners pay; there are no ads.** Subscription revenue is split by completed, retained learning.
- **A written review standard** keeps out padding, teasers and cliffhangers; openings are factual, not teasers.
- **Plan for gaming.** Creators will write easy checks, so the platform runs its own spaced checks and has review stages (verified creators, reviewed decks).

### Cold start: a tool first, the network later

Expert creators already have long-form content that people don't finish. The way in is a tool: **"Turn your long-form content into completable decks."** This is **relifying** (see Research in the ubiquitous language): AI splits the content into cards and drafts checks and relations, citing the source; the creator edits, evaluates and verifies. Creators get value on day one without needing an audience, and every deck they publish adds to the shared graph, so the network effect builds up as a side effect. Substack grew the same way: a useful tool first, the network later.

---

## Direction under validation: B2B (internal learning)

Companies already have the content (Confluence, Notion, Google Docs, READMEs) but new joiners, knowledge transfer and training still fail. Relifying those docs into decks and tracks gives a verified, ordered onboarding graph per organisation.

| REL concept | In a company |
|---|---|
| Card / Deck | One piece of internal knowledge / one topic in a sitting ("Payments service basics") |
| `requires` relations | The order a new joiner should learn things |
| Track | A role's onboarding ("Backend engineer, weeks 1–2") |
| Review | The subject-matter expert or doc owner signs off |
| Citations, `updates` | Flag cards as possibly stale when the source doc changes |
| Recall | Measured onboarding outcomes, not "they read the wiki" |

- **Why it may be stronger than B2C:** content already exists (no authoring cold start), learners are assigned (completion less of a gamble), and there is a clear buyer and budget (engineering managers, L&D) for faster time-to-productivity.
- **Hybrid graph:** private organisation cards can `require` public cards (e.g. "Our Kafka setup" requires the public "Kafka partitions" deck), so the public graph becomes the foundation every organisation builds on. Relations may point from private to public, never the other way.
- **Competition:** Guru (verified knowledge cards, closest), Glean / Notion AI / Confluence AI / ChatGPT Enterprise (answers over docs), Trainual / Sana / 360Learning (onboarding and training). REL's edge must be the combination: learning order, measured recall, and docs relified into decks with human verification ("understand this system in order", not "find this fact").
- **Risks:** internal docs go stale fast (needs source sync and light expert review); enterprise requirements (SSO, provisioning, permissions mirroring source docs, audit, SOC 2, connectors) are a large build; private graphs weaken the cross-customer network effect; focus for a one-person team.
- **Needs later:** workspaces, permissions per workspace, assignments (a manager assigns a track with a due date), team reporting, connectors.
- **Validation:** talk to 5–10 engineering managers or L&D leads about onboarding pain; relify one real onboarding area into a deck and test it with new joiners.

---

## Technical direction

- **Domain-driven design (DDD) from day 1.** Bounded contexts follow the ubiquitous language above; each context owns its data.
- **Modular monolith in a monorepo**, deployed as a single container for now. Contexts are split into services later.
- **Six services:** User, Knowledge, Review, Learning, Research, and a Gateway (BFF).
- **Go**, with **protobuf contracts from day 1**. Sync calls use gRPC; async domain events use SQS or Kafka.
- **Datastores (Knowledge):** MongoDB as source of truth, S3 for media, Neo4j as a projection of published knowledge.
- Details live in [technical.md](technical.md) (backend) and [frontend.md](frontend.md) (apps).

---

## Roadmap and validation

### Phase 0 — what to measure (~6 weeks)

| Signal | Good sign | Warning sign |
|---|---|---|
| Completion | Over 50% finish the deck | Most drop off in the first third |
| Recall | Checks after 2 weeks mostly correct | Recall close to zero |
| Pull | "What's the next deck?" | Silence |
| Consistency | Publishing every week | Skipping by week 3 |

---

## Open questions

1. **Which subject for the first deck?** One you're an expert in. Backend and system design is the obvious candidate, but ByteByteGo already covers it; a narrower slice such as *distributed systems through real production incidents* may stand out more.
2. **Who are the first 20 learners**, and at what level (junior engineers, senior engineers, leaders)?
3. **What's the written verification standard?** Primary sources per claim, fact kept apart from opinion, a public corrections log.
4. **Where does gamification stop?** Progress yes, streak-loss anxiety no. Write the line down now.
5. **Which media for the first deck?** Technical subjects likely need diagrams; video costs more to produce and verify.
6. **How much news?** A thin hook layer from day one, or added after the first deck?
7. **Business model later:** learner subscription, B2B onboarding decks, or creators selling decks? (B2B is being validated, see above.)
