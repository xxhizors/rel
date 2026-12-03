# REL — Technical design

> Living document. Draft. Terms come from the ubiquitous language in [project.md](project.md); if a term here disagrees, project.md wins.

---

## Principles

- **Domain-driven design from day 1.** Bounded contexts are defined up front and named in the ubiquitous language. Each context is a **module** with its own domain model.
- **Modular monolith now, services later.** All modules run in one process and deploy as **a single container**. Each module is built so it can be split into its own service later.
- **Monorepo.** All modules, shared contracts and the web app live in one repository.
- **Module boundaries are hard.** A module owns its data; no module reads another's storage. Modules talk only through their public API (queries and commands) and domain events, never through each other's internals.
- **Go.** All backend modules are written in Go.
- **Contracts in protobuf from day 1.** Each module's API is defined in `.proto` under `/contracts`. Generated Go types and interfaces are used in-process now; the same contracts are served over gRPC once modules are split.
- **Sync: gRPC. Async: SQS or Kafka.** Queries and commands between modules use gRPC (in-process for now). Domain events go through a message broker (SQS or Kafka) once modules are split; an in-process event bus with the same interface is used until then.
- **Storage per module.** Each module picks the store that fits its model (local files, graph database, or other). Not decided yet.

### Repository layout (draft)

Every service and app is its own folder at the repo root. Every Go service folder has the same internal structure.

```
/go.work                      Go workspace tying all Go modules together
/user/        go.mod (rel/user)       domain/ repository/ service/
/knowledge/   go.mod (rel/knowledge)  domain/ repository/ service/ handler/ (gRPC)
/review/      go.mod (rel/review)     domain/ repository/ service/
/learning/    go.mod (rel/learning)   domain/ repository/ service/
/gateway/     go.mod (rel/gateway)    service/ (screen builders), handler/ (Connect server, CORS); no domain
/cmd/         go.mod (rel/cmd)        rel/: the server, wiring every service into one process (the modular monolith); seed/: sample data over gRPC
/contracts/   go.mod (rel/contracts)  proto/rel/<service>/v1/*.proto → gen/go/rel/<service>/v1 (buf lint + buf generate)
/pkg/         go.mod (rel/pkg)        shared Go libraries (copied from go-commons)
/dashboard/                   Next.js: creator and internal (review) dashboards
/app/                         Next.js viewer app: mobile-first PWA (see frontend.md)
/packages/contracts-ts/       TypeScript generated from contracts/proto (buf, protoc-gen-es)
/packages/core/               portable app code: gateway client, screen helpers (no DOM, no React)
```

**One Go module per folder from day 1.** A service can only import another service's exported packages through its module, and the boundary is visible in each `go.mod`. Only `cmd/` depends on every service.

**Frontend:** both apps use Next.js; a React Native app follows only if PWA performance is not good enough. Layouts are **server-driven**: the gateway returns screens made of widgets and the apps render them, so most layout changes need no app release. Details in [frontend.md](frontend.md).

### Code conventions (from iroh)

- **Layers:** handler → service → repository → domain. Domain does no I/O and imports nothing from other packages in the repo.
- **Domain:** entities own their invariants via `Validate()` and pure functions that take values and return values. No helpers that mutate silently.
- **No cross-service imports of internals.** A service's domain never imports another service's domain; it refers to other services' objects by ID only.
- **Heavy structs are always pointers.** Entities, aggregates, versions, content value objects, request/result types and events are passed, returned, stored in fields and held in slices as pointers (`*CardVersion`, `[]*MediaItem`). Only small identifier/key types stay values: `CardRef`, `NodeRef`, `VersionRef`, `ClosureGap`, enums, and similar types used as map keys or compared with `==`.
- **Pointers never mean hidden mutation.** A function given a pointer does not modify what it points to; to change something it returns a new pointer (copy, then change). Tests check inputs are unchanged.
- **Interfaces:** prefixed `Base…` (`BaseDeckRepository`, `BaseReviewService`), each with a pegomock `//go:generate` directive. Implementations named by technology (`File…`, `Postgres…`, `Mock…`).
- **Context and errors:** every service and repository method takes `lib.CustomContext` and returns `lib.CustomError`.
- **Wiring:** manual constructor injection in `main.go`.
- **Tests:** table-driven `*_test.go` next to the code; mocks injected for service tests. Repository tests run against the real databases from `docker compose` and are tagged `integration` (`go test -tags integration ./...`).
- **Mocks:** pegomock, generated as normal package files so other packages can use them: `//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_<name>.go --package=<pkg> --self_package=<import path> <Interface>`, then `go generate ./...`.
- **Go version:** 1.26 for every module (pegomock needs a recent `golang.org/x/tools`).
- **Domain review gate:** domain changes are shown for review before they are written.

---

## Services

Six services. Each is one bounded context (except the gateway, which has no domain), runs as a module inside the monolith today, and can become its own deployable later.

```
                 ┌─────────────── Gateway (BFF) ───────────────┐
                 │  reader routes · creator routes · auth check │
                 └──┬──────────┬──────────────┬──────────────┬──┘
                    │          │              │              │
              ┌─────▼───┐ ┌────▼──────┐ ┌─────▼─────┐ ┌──────▼─────┐
              │  User   │ │ Knowledge │ │  Review   │ │  Learning  │
              └─────────┘ └─────▲─────┘ └───────────┘ └────────────┘
                                │ drafts via Knowledge's API
                          ┌─────┴─────┐
                          │ Research  │  (relify raw sources with AI)
                          └───────────┘
```

| Service | Owns | Domain type |
|---|---|---|
| **User** | Identity, login, roles (creator, viewer, reviewer), profiles | Generic |
| **Knowledge** | Cards, media items, decks, tracks, tags, relations (between cards or decks), all versions (draft to published), traversal APIs | Core |
| **Review** | The verification workflow: submissions, reviewers, decisions, review standard, content audit trail | Core (the moat) |
| **Learning** | Deck sessions, track progress, card completion, time on card, check attempts, recall, spaced checks | Core (outcomes) |
| **Research** | Sources, relify jobs, relify spec, proposals, citations, evaluations. Turns raw content into proposed cards, decks and relations with AI | Core (authoring at scale) |
| **Gateway** | One BFF with separate route groups for reader and creator apps; auth check; aggregation across services | No domain logic |

Later, not in scope yet: **Creator** (creator profile, ownership, earnings), **Payouts**, **News**, **Analytics** (outcome metrics, creator ranking).

**Cross-cutting, not a service:** a system audit log (who did what, across all services) is shared middleware in `/pkg`. The content audit trail (who reviewed what and why) belongs to Review.

### User

- **User** — id, identity-provider subject id, name, email, roles.
- **Role** — creator, viewer, reviewer. One user can hold several roles. Roles are not called "tags"; tag means a content label.
- Kept deliberately thin; login and email verification belong to an off-the-shelf identity provider. No learning data lives here.

Invariants:

- A user always has at least one role.
- The last reviewer cannot lose the reviewer role (the caller passes the current reviewer count).

### Knowledge

Owns all content, **drafts included**: it is the only place content is stored.

Aggregates:

- **Card** — identity + list of **card versions**. A card version holds ordered media items and tags.
- **Deck** — identity + list of **deck versions**. A deck version holds an ordered list of pinned card versions, tags and its own checks (synthesis across its cards). A card version holds the checks that recall its idea; they travel with the card into every deck. The finish screen shows the cards' checks in reading order, then the deck's.
- **Track** — identity + list of **track versions**. A track version holds a title and ordered **steps** (`{kind: deck | track, id}`), not pinned: each deck and track version is itself reviewed, and readers get the latest published. Validation flattens nested tracks (latest published versions), refusing cycles, unpublished steps and a deck reached twice, and checks the flattened order respects deck `requires` (`ExpandTrack`, `ValidateTrackOrder`). Versions saved before nesting (`deckIds`) are read as deck steps. Neo4j: `(:TrackVersion)-[:INCLUDES {position}]->(:Deck | :Track)`. Reading: `ListPublishedTracks` and `GetPublishedTrack` return stats (deck count, minutes) over every deck, nested ones included.
- **Relation** — a directed link between two nodes (card or deck), read as "From  To", with optional data (`map[string]string`). Carries a status; reviewed with the submission that adds it.
- **Relation type** — a closed enum with one table of rules per type: allowed endpoints, whether it orders reading, whether it must stay acyclic, allowed data keys. Graph checks read these rules instead of hard-coding types. First cut: `requires` (card→card, deck→deck; orders reading; acyclic), `follows`, `updates` (needs `reason`), `contradicts` (needs `reason`, optional `source`), `see_also` (card→deck: further reading, shown as a link at the end of the card; doesn't order reading or forbid cycles; reading returns only published links to published decks).
- **Tag list** — the fixed, reviewed list of tags.

**Version status:** `draft` → `in review` → `published`, or back to `draft` if rejected. Only Review's decision moves a version to `published`. Published versions are immutable.

Invariants:

- Every non-text media item has a text equivalent.
- A deck version has at least one card.
- A deck version pins card versions, never "latest".
- Readers only ever see published versions.
- A deck's card order respects `requires` (hard rule); closure gaps produce warnings (soft rule).
- Each step in a track follows a deck → deck relation that orders reading.
- No `requires` cycles.

Traversal (prerequisites, "builds on" / "leads to") is supported by the Neo4j projection; its API is deferred (see open questions).

### Review

Owns the journey of content from creation to publish, not the content itself.

Aggregates:

- **Submission** — what is sent for review, approved or rejected as one unit, with status `open` → `approved` / `rejected` and an optional assigned reviewer. Three kinds:
  - **Deck submission** — a deck version **plus every new or changed card version it introduces**.
  - **Card submission** — a card version edited on its own (outside any deck change).
  - **Track submission** — a track version.
  - Any submission may also carry the relations it adds.
- **Review decision** — approve or reject, by whom, against which review-standard version, with a result for every checklist item and a comment. Approving requires every item to pass; rejecting requires a comment. Marked **self-reviewed** when the reviewer is the author.
- **Review standard** — the written checklist that reviewers apply (sources per claim, fact vs opinion, no teasers or padding, text equivalents present).

Every step is recorded, forming the content audit trail.

Rules:

- Only a user with the **reviewer** role can approve or reject a submission.
- At least one reviewer exists at all times.
- **Self-approval is allowed.** A reviewer may approve their own submission; the decision is recorded as self-approved in the audit trail.

### Learning

Owns everything a learner does with published content.

Aggregates:

- **Deck session** — one learner, one pinned deck version: a copy of the card order, current position, completed cards, time on card, finished or not. Changed only through `MoveForward`, `JumpTo` and `Finish`, which return a new session.
- **Track enrollment** — a learner following a track.
- **Track progress** — computed, not stored: decks finished / decks in the track, plus the next unfinished deck.
- **Check attempt, recall, spaced schedule** — deferred until the check format is decided.

Invariants:

- Jumping ahead does not complete skipped cards.
- Going back never undoes completion.
- A session stays on the deck version it started with.
- A deck is complete on Finish deck, which is only available on the last card.
- A finished session never changes; reading the deck again starts a new session.
- Time on card adds up across visits and is never negative.
- Recall is separate from completion (model deferred).

**Built so far** (module `learning`, `rel/learning`): deck sessions in MongoDB (`deck_sessions`) and `ProgressService` behind the gRPC `LearningService` (`learning/v1`). The learner is the caller (`x-learner-id` metadata, set by the gateway); until accounts exist it is an **anonymous reader id**, a random id the viewer keeps in an httpOnly cookie (`rel_learner`, one per device, made by `app/proxy.ts`), to be linked to an account later.

- `RecordProgress`: "the reader is now on card X" for a deck version and its card order: on opening the deck, on every page turn, and with `finish` on the last card. The next card completes the card left; anything else is a jump. A reading on another version is left and a new one starts (readers always see the latest published version). Time per turn is capped at 15 minutes and counts only while the page is visible.
- **Read state** (`ComputeDeckState`, never stored): a deck is *read* once any session finished; *in progress* when its latest session is unfinished (that is the reading to resume); otherwise *unread*. Reading again keeps it read. A track is read when all its decks are; started when any is opened (`ComputeTrackProgress`; the caller flattens nested tracks).
- `GetDeckStates`, `GetTrackProgress`, `ListInProgress` (decks to resume, most recent first) serve the gateway.
- Order: the browser sends each report at once (with `keepalive`, so a turn just before leaving is kept); the viewer's `/api/progress` applies one reader's reports one at a time in arrival order (one viewer process for now).
- Not built yet: track enrolment, linking a device's history to an account, checks and recall.

### Research

Turns raw sources into proposed knowledge (relifying). Writes through Knowledge's API.

**Built so far** (module `research`, `rel/research`): the domain (`Source`, `Proposal` with proposed tags, cards, relations, decks and tracks, item decisions and the Knowledge id each became), `ApplyService` (accepted items → Knowledge drafts, in dependency order, never submitting), proposals as YAML files (`research/proposals/`, checked by a test), the relify spec (`research/spec/relify.md`: one living document with a version number; proposals record the version they followed, earlier versions are in git) and `cmd/relify`, which applies a proposal. A proposed card has the **same shape as a Knowledge card**: media items of any type (text, image, video, audio, interactive, diagram) in any order; files a proposal brings in name their `file` and a required `credit`, and relify uploads them through Knowledge's checked upload before applying (Research never reads files; `ApplyService` refuses an item whose file is not uploaded). Knowledge's image, video and audio templates carry an optional `credit` (who made the file, its licence), part of the content hash and shown with the caption. Applied proposals (with the Knowledge ids each item became, for this local store) are kept in `research/proposals/.applied/` (ignored by git). Relify's `-accept-all` and `-publish` flags stand in for the creator and Review until the dashboard and Review exist. **Readers' questions** (`ResearchService.RecordQuestion` / `ListQuestions`, MongoDB `questions`): the reader's question about a card version, with the deck and track it was read in; no identity until accounts. The gateway passes questions on (`ReaderService.RecordQuestion`); `cmd/questions` lists them by deck and card for creators until the dashboard exists. Not built yet: relify jobs, the AI client, proposal storage, evaluation, semantic search.

```
Source(s) ──▶ extract text ──▶ relify (AI, against the relify spec) ──▶ Proposal
                                                                          │
                 creator: accept / edit / discard each item, run Evaluate │
                                                                          ▼
                       Knowledge API: Create…Draft / Update…Draft / AddRelation (drafts only)
                                                                          ▼
                                      existing flow: Validate → Submit → Review → Publish
```

Aggregates (draft):

- **Source** — id, kind (`text`, `markdown`, `url` first; files and transcripts later), title, URI, content hash, extracted text, attribution and licence, added by.
- **Relify job** — sources, requested by, relify spec version, model, status (queued → running → ready / failed).
- **Proposal** — proposed cards (content plus citations), decks, relations (to proposed or existing cards), checks and suggested tags; each item pending / accepted / edited / discarded, and once accepted, the Knowledge id it became.
- **Relify spec** — versioned generation rules (card and deck format and constraints).
- **Evaluation** — advisory critique of a proposal item or draft against the spec and the review standard.

Rules:

- **AI output only ever becomes drafts**, written through Knowledge's public API (never its storage). Human verification is unchanged.
- **Every proposed card carries citations** to its sources.
- **Relify into the existing graph:** before proposing a new card, look for existing cards on the same idea (semantic search) and propose reuse and relations instead.
- **Evaluation is advice only.**
- **Jobs run in the background** (a queue; SQS fits the async plan).

Infrastructure needed: an AI model client (interface; Claude), a job queue, text extraction (HTML/markdown first), semantic search over cards (embeddings; Neo4j 5 vector indexes are a candidate).

Risks: licensing of third-party sources for public content (prefer own and openly licensed sources; always attribute); plausible but shallow cards (spec, citations and evaluation must speed up review, not replace it); model cost on long sources (limits per user, later per workspace).

### Gateway

- One BFF, with separate route groups for the reader app and the creator app.
- Verifies the user's identity (via User) on every request, then calls services over gRPC (in-process for now).
- Combines responses, e.g. a deck page = deck version from Knowledge + the learner's session from Learning.
- **Builds screens** for the apps: server-driven layouts made of typed widgets (`GetScreen`), served over Connect-RPC (HTTP + JSON) so browsers can call it. See [frontend.md](frontend.md).
- Holds no domain rules and no data of its own.
- Reads services only through their public gRPC contracts, even in the monolith: `cmd/rel` dials its own gRPC address, so splitting the deployment later changes nothing in the gateway. It depends on a narrow interface (`BaseKnowledgeReader`: `ListTags`, `ListPublishedDecks`, `GetPublishedDeck`) that the generated client satisfies.
- **Reader:** the viewer's server sends the reader id as `x-rel-learner`; the gateway checks its shape and passes it to Learning. Screens then carry a `ReadState` on deck and track thumbnails and track steps ("Read", "3 of 8 read"), home starts with a "Continue reading" row (decks opened in their track), a started track's header offers "Continue: <next part>", and the deck reader gets `start_index` (where the reader left off). Without a reader, or when Learning is down, screens show everything unread instead of failing. `ReaderService.RecordProgress` passes page turns on.
- Errors from services keep their gRPC code (gRPC and Connect share code numbers). A deck that is not published gets a screen with an empty state, not an error, so the app needs no special case.

---

## Knowledge service design

### Storage: three stores, one source of truth

| Store | Role | Holds |
|---|---|---|
| **MongoDB** | **Source of truth** | Everything: cards, card versions, decks, deck versions, tracks, track versions, relations, tags, media assets (metadata). |
| **S3** (SeaweedFS locally) | Heavy media files | `assets/{assetId}`. Immutable: a new file is a new asset, so assets are reused safely across versions. |
| **Neo4j** | **Projection of published knowledge only**, for traversal, cycle checks and pin lookups | A copy of only the fields it needs. Drafts and in-review content never enter it. Can always be rebuilt from MongoDB. |

- **Writes go to MongoDB first**, in a transaction when several documents change (Submit, ApplyDecision).
- **Only publishing writes to Neo4j.** When a submission is approved, the service writes MongoDB first, then the published versions, tags and relations to Neo4j (dual write; a change-stream projector can replace it later). Every Neo4j upsert is idempotent.
- **Retry rule.** If the Neo4j write fails, the call returns an error. On retry the service checks MongoDB: if the change is already there (e.g. already published), it only redoes the Neo4j write and returns success.
- **Checks that involve drafts** (card order, closure, track steps) use MongoDB. The cycle check for new `requires` relations loads the published graph reachable from them from Neo4j and adds the submission's relations in memory.
- **Rebuild** replays every MongoDB document into an empty Neo4j. This is also how we would move to another graph database.
- **Neptune-compatible queries.** Graph queries stay within the openCypher subset AWS Neptune supports (no APOC, no Neo4j-only syntax such as quantified path patterns; uniqueness comes from `MERGE` on our ids, with Neo4j constraints only as a safety net). `pkg/neo4j` uses the Bolt driver, which Neptune also accepts.
- **Reads:** traversal, lists and "which decks pin this card version" come from Neo4j. Full version details come from MongoDB. Published versions never change, so they can be cached (HTTP cache or CDN) in front of the API.
- **Content hash:** each card and deck version stores a SHA-256 of its content (including each referenced asset's hash). Review records the hash it approved, so what was verified is provably what learners see.

### MongoDB collections

`cards`, `card_versions`, `decks`, `deck_versions`, `tracks`, `track_versions`, `relations`, `tags`, `media_assets`. Version collections are keyed by (id, version). Published versions are never modified except for status fields set at publish time.

### Media items (templates)

- A media item is a **tagged union**: common fields `ID` (stable within the card) and `Type`, plus exactly one content template, the one `Type` names. In proto this is a `oneof`.
- Templates: **text** (`Markdown`), **image** (`AssetID`, `Alt`, `Caption`), **video** (`AssetID`, `Transcript`, `Caption`, `PosterAssetID`, `DurationSeconds`), **audio** (`AssetID`, `Transcript`, `DurationSeconds`), **interactive** (`AssetID`, `Description`), **diagram** (`Syntax` = mermaid, `Source`, `Alt`, `Caption`; rendered by the client from text).
- Each template provides: draft validation, ready validation, plain text (search, text-to-speech, AI drafting, accessibility), the assets it references (with the asset type each must be), its hash input, and its **estimated time**. Adding a type = one template, one pointer on `MediaItem`, one proto `oneof` case, one renderer per client.
- **Text is restricted Markdown**, checked on every save (create/update), not only at submit: paragraphs, `##`/`###` subheadings, *italic*, **bold**, `code`, fenced code blocks, lists nested at most two deep, blockquotes, http(s) links. Refused: HTML, images (use an image item), `#` and `####+` headings, indented code, horizontal rules. Tables and footnotes are not enabled. Parsed with `goldmark`.
- Item ids are not part of the content hash.

### Estimated time

- Each template estimates its seconds: **text** words ÷ 200 per minute; **image** 10 s plus caption words (alt text is for screen readers, not counted); **diagram** 20 s plus caption words; **video/audio** `DurationSeconds`, or transcript words ÷ 150 per minute when unknown, plus caption words for video; **interactive** 60 s. Constants live in `domain/time.go`, to be tuned from reader behaviour.
- A card's time is its **`TimeOverrideSeconds`** when the creator set one (1–1800; 0 = not set), otherwise the sum of its media items. The override is content: shown to readers, so it is in the content hash (omitted when 0, so older hashes are unchanged).
- A deck's time is the sum of its cards' times, rounded up to minutes, at least 1 minute. There is no deck override: a deck's time follows from its cards, and an overridden card carries its time into every deck that reuses it.
- Reading RPCs return it in `DeckStats{card_count, estimated_minutes}`.

### Provenance

- **Card versions** carry `*Provenance` (nil when nothing is recorded): optional **citations** (source id or URL, locator, optional excerpt up to 500 characters, display title) and a **generation**. **Deck versions** carry a `*Generation` only. A nil generation means nothing is recorded and is treated as created by a person.
- **Generation** = `Auto` (true when AI created the content, false when a person did) plus free-form `Metadata` (model, spec version, proposal id, job id, …; at most 20 entries, keys ≤ 64 and values ≤ 1024 characters). Knowledge never reads the metadata.
- **`Auto` is sticky:** editing an AI-created draft, or starting a new version after a published AI-created one, keeps it true.
- **Citations are never required**, not even for AI-created content. When present, review readiness checks each is well-formed.
- **Hashing:** a card's content hash includes its citations (except the display title). Generation is never hashed.
- **Readers do not see generation** for now: the reading service clears it. Reviewers and authors see it. Not copied to Neo4j; "cards citing source X" is a MongoDB query.

### Media assets

- **MediaAsset**: id, type, S3 key, MIME type, size, SHA-256, uploaded by, created at. Immutable.
- A deck version may have a **cover image** (`CoverAssetID`, an image asset): checked at review readiness like card media and part of the deck's content hash (by the file's SHA-256).
- **Download URLs:** `GetMediaURLs` signs a short-lived (1 hour) URL per asset for readers' browsers; the gateway uses it for deck covers and for card media (`asset_urls`). URLs are signed for `REL_S3_PUBLIC_ENDPOINT` when set (the address browsers reach: a CDN, or a tunnel locally), otherwise for the storage endpoint itself.
- A card's media item references an asset by id and carries its own **text equivalent** (the same image may need different alt text in different cards).
- `CreateAssetUpload` records the asset and returns a presigned URL; the dashboard then uploads the file straight to S3.
- The asset record exists before its file is uploaded. The service checks the file exists in S3 (with the expected size) whenever a card using the asset is saved or submitted; The presigned URL binds content type, size and SHA-256; AWS S3 rejects any other file. The local SeaweedFS (with credentials, so signatures are checked) enforces type and size but not the SHA-256; checksum enforcement therefore relies on AWS S3 (test runs with `REL_S3_VERIFIES_CHECKSUM=true`). Verifying hashes ourselves (once per asset) can be added later if needed. Records whose file never arrives are left unused (cleanup job later).

### Neo4j projection model

```
(:Card)──HAS_VERSION──▶(:CardVersion)──TAGGED──▶(:Tag)
   │                         ▲
   │ REQUIRES / FOLLOWS /    │ CONTAINS {position}      (pinned card version)
   │ UPDATES / CONTRADICTS   │
   ▼                         │
(:Card)              (:DeckVersion)◀──HAS_VERSION──(:Deck)──REQUIRES──▶(:Deck)
                             │                        ▲
                             └──TAGGED──▶(:Tag)       │ INCLUDES {position}   (not pinned)
                                                      │
                                     (:TrackVersion)◀──HAS_VERSION──(:Track)
```

| Node | Properties copied from MongoDB |
|---|---|
| `Card`, `Deck`, `Track` | `id`, `authorId` |
| `CardVersion` | `cardId`, `version`, `contentHash` |
| `DeckVersion`, `TrackVersion` | as above, plus `title` |
| `Tag` | `slug`, `name` |

| Relationship | Properties |
|---|---|
| `HAS_VERSION`, `TAGGED` | none |
| `CONTAINS` (DeckVersion → CardVersion), `INCLUDES` (TrackVersion → Deck) | `position` |
| `REQUIRES`, `FOLLOWS`, `UPDATES`, `CONTRADICTS` (one Neo4j type per relation type) | `id`, `data_<key>` |

- **Domain relations attach to Card and Deck identities, not versions.** A relation is a fact about the idea. Review enforces that a new version keeps the same idea; a changed idea is a new card.
- Everything in the graph is published, so no status is stored and no query filters on it.
- Constraints: unique `Card.id`, `Deck.id`, `Track.id`, `Tag.slug`; unique (`cardId`, `version`) on versions.

### API (gRPC, minimum)

**Validation vs review.** Validation is the automated check inside Knowledge (structure, order, cycles, tags, uploaded assets, track steps). Submit runs the same validation, so nothing invalid reaches a reviewer. Review is the human check in the Review service against the review standard.

The caller's user id comes from the request context, set by the gateway; requests never carry an author id.

| Group | RPC | Notes |
|---|---|---|
| Tags | `ListTags`, `CreateTag` | |
| Media | `CreateAssetUpload` | Records the asset and returns a presigned upload URL in one call. |
| Cards | `CreateCardDraft`, `UpdateCardDraft`, `GetCard`, `ValidateCard` | Create returns a server-generated id for an empty draft v1 (a retried create leaves at most an empty draft). Update: latest draft is updated; latest published starts a new draft version; in review is refused. Only the author updates drafts. Drafts may be incomplete: saving checks structure only. |
| Decks | `CreateDeckDraft`, `UpdateDeckDraft`, `GetDeck`, `ValidateDeck` | ValidateDeck returns errors (order, cycles, tags, pinned cards) and closure warnings. |
| Tracks | `CreateTrackDraft`, `UpdateTrackDraft`, `GetTrack`, `ValidateTrack` | |
| Relations | `AddRelation`, `RemoveRelation` | AddRelation is idempotent on (from, to, type). Only draft relations can be removed. |
| Publishing | `Submit` | Runs the same automated validation as Validate…; refuses on any error. Then moves the subject to in review. A deck submission automatically includes the draft card versions it pins; relations are listed explicitly. A track submission requires all its decks to be published. Publishes `VersionSubmitted`. |
| | `ApplyDecision` | Publishes or returns to draft everything in a decided submission. Idempotent. |
| Reading | `GetPublishedDeck`, `GetPublishedTrack`, `ListPublishedDecks` | Latest published version, with card content resolved. |

### Service layer (`knowledge/service`)

- One `Base…Service` per area: Tag, Asset, Card, Deck, Track, Relation, Publishing, Reading. Each takes the shared `Deps` (repositories, graph, file store, transactions, event publisher, clock, id generator), so tests inject mocks and a fixed clock.
- **Readiness checks live in one place** (`validator`) and are used by both `Validate…` and `Submit`. They consider published relations plus the relations being submitted (`Validate…` previews the caller's own draft relations).
- **Submit:** load → validate → compute content hashes (deck hash over its cards' hashes) → move everything to in review in one MongoDB transaction → publish `VersionSubmitted`. If the subject is already in review, it is a retry: nothing is saved and the event is published again.
- **ApplyDecision:** move every version and relation to published (or back to draft) in one MongoDB transaction, skipping anything already there (retry). On approval, then write tags, identities, versions and relations to Neo4j and publish `…VersionPublished`. A failed graph write returns an error; the retry finds MongoDB already published and only redoes the graph.
- `BaseEventPublisher.Publish` takes `interface{}` rather than `any`: the pegomock version in use cannot mock the `any` alias.

### Handlers and running locally

- `knowledge/handler` implements the gRPC `KnowledgeService`: it maps proto ↔ domain and service errors ↔ gRPC status codes (InvalidRequest → InvalidArgument, Forbidden → PermissionDenied, NotFound → NotFound, UnprocessableEntity → FailedPrecondition, AlreadyExists → AlreadyExists, InvalidUser → Unauthenticated, anything else → Internal). No rules live here.
- **Caller identity:** the user id travels in gRPC metadata `x-user-id`, set by the gateway after authentication. The knowledge service trusts it because only internal callers can reach it.
- **`ApplyDecision`** is for the Review service only; the gateway must never expose it.
- **Run:** `docker compose up -d`, then `go run ./cmd/rel` (gRPC on `:9090`, reflection enabled for `grpcurl`; gateway on `:8080`). Configuration is env-only (`REL_GRPC_ADDRESS`, `REL_GATEWAY_ADDRESS`, `REL_GATEWAY_ALLOWED_ORIGINS` (comma-separated, default `http://localhost:3000`), `REL_HOME_PINNED_TRACKS` (comma-separated track titles shown first on home, default `What is REL?`), `REL_MONGO_URI`, `REL_MONGO_DATABASE`, `REL_NEO4J_*`, `REL_S3_*`), with defaults matching docker-compose.
- **Try the gateway:** `curl -H 'Content-Type: application/json' localhost:8080/rel.gateway.v1.ReaderService/GetScreen -d '{"name":"home"}'`.
- **Sample data:** `go run ./cmd/seed` creates and publishes the "Replication basics" deck (6 cards, 5 `requires` relations, 3 tags) through the gRPC API. Each run creates a new deck; tags are reused.
- Events are logged (`LogEventPublisher`) until a consuming service exists.

---

## Domain events (draft)

| Event | Published by | Consumed by |
|---|---|---|
| `VersionSubmitted` | Knowledge | Review (open a submission) |
| `SubmissionApproved` / `SubmissionRejected` | Review | Knowledge (publish the versions and relations together, or return them to draft) |
| `CardVersionPublished` | Knowledge | Knowledge (notify authors of decks that pin an older version) |
| `DeckVersionPublished` | Knowledge | Learning (register the deck's checks) |
| `CardCompleted` | Learning | Analytics (later) |
| `DeckFinished` | Learning | Learning (offer checks, schedule spaced checks, update track progress) |
| `CheckAnswered` | Learning | Analytics (later) |

---

## Open technical questions

- **Datastore per service.** Knowledge: decided (MongoDB + S3 + Neo4j, see above). Learning, User and Review: not decided.
- **Research: model, embeddings and job queue.** Which embedding model and vector store (Neo4j vector index or a separate one); SQS for relify jobs.
- **Workspaces (B2B).** Deferred. When added: a workspace id on every Knowledge and Research document, scoped queries and indexes, per-workspace roles, and relations allowed from private to public only.
- **SQS or Kafka.** Which broker for domain events once services are split.
- **Traversal API.** Prerequisite/dependent traversal over the graph is deferred until we know how the apps will use it; the contract will be designed then. The Neo4j projection still supports it.
- **Check format and recall grading.** Deferred. `Check` holds only a prompt and an answer for now.
- **Phase 0 scope.** Which services are built first, how authoring happens, and which media are supported.
