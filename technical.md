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

### Module layout (draft)

```
/contexts/<context>/
  domain/          aggregates, value objects, domain events (no framework or storage code)
  application/     use cases (commands, queries), event handlers
  infrastructure/  storage adapters, event bus adapter
  api/             the module's public interface; the only thing other modules may import
/contracts/        .proto definitions for module APIs and events
/pkg/              shared Go libraries (logging, config, gRPC, broker adapters)
/app/              composition root: wires modules into one process and one container
/web/              learner-facing web app
```

---

## Bounded contexts (draft)

| Context | Owns | Type |
|---|---|---|
| **Content** | Cards, media items, decks, tracks, versions, the tag list | Core |
| **Graph** | Relations between cards, deck relations, validation (ordering, closure, cycles) | Core |
| **Learning** | Per-learner deck progress, track progress, card completion, time on card | Supporting |
| **Assessment** | Check attempts, recall, spaced-check scheduling | Core (outcomes) |
| **Identity** | Learners and authors, login | Generic (use off-the-shelf) |
| **Reader API** | Composes data from the other services for the web app (backend-for-frontend) | Supporting |

Later contexts, not in scope yet: **Creator** (onboarding, ownership), **Payouts**, **News**, **Analytics** (outcome metrics, creator ranking).

### Content

Aggregates:

- **Card** — identity + list of **card versions**. A card version holds ordered media items and tags. Immutable once published.
- **Deck** — identity + list of **deck versions**. A deck version holds an ordered list of pinned card versions, tags and its checks. Immutable once published.
- **Track** — named, ordered list of decks.
- **Tag list** — the fixed, reviewed list of tags.

Invariants:

- Every non-text media item has a text equivalent.
- A deck version has at least two cards. (No single-card decks.)
- A deck version references card versions, never "latest".

### Graph

Aggregates:

- **Relation** — card → card, typed (`requires`, `follows`, `updates / contradicts`).
- **Deck relation** — deck → deck, authored.

Responsibilities:

- Validate a deck's card order against `requires` (hard rule).
- Warn on closure gaps (soft rule).
- Validate that each step in a track is a deck relation.
- Reject `requires` cycles.

### Learning

Aggregates:

- **Deck session** — one learner, one pinned deck version: completed cards, time on card, finished or not.
- **Track progress** — one learner, one track; derived from deck sessions.

Invariants:

- Jumping ahead does not complete skipped cards.
- Going back never undoes completion.
- A session stays on the deck version it started with.
- A deck is complete on Finish deck.

### Assessment

Aggregates:

- **Check attempt** — learner, check, answer, correct or not, when.
- **Spaced schedule** — when each learner's checks come back.

Recall is computed from check attempts.

---

## Domain events (draft)

| Event | Published by | Consumed by |
|---|---|---|
| `CardVersionPublished` | Content | Graph (re-validate decks), Content (notify deck authors) |
| `DeckVersionPublished` | Content | Graph (validate), Assessment (register checks) |
| `TrackPublished` | Content | Graph (validate) |
| `RelationAdded` / `RelationRemoved` | Graph | Content (closure warnings shown to authors) |
| `CardCompleted` | Learning | Analytics (later) |
| `DeckFinished` | Learning | Assessment (offer checks, schedule spaced checks), Learning (track progress) |
| `CheckAnswered` | Assessment | Analytics (later) |

---

## Open technical questions

- **Datastore per service.** Local files or a graph database for Content and Graph; what for Learning and Assessment?
- **Content ↔ Graph coupling.** Publishing a deck needs a Graph check (ordering by `requires`). Synchronous call at publish time, or publish-then-validate?
- **Track ownership.** Tracks are curated in Content but validated against deck relations in Graph. Should tracks live in Graph instead?
- **SQS or Kafka.** Which broker for domain events once modules are split.
- **Common libraries.** Source of shared Go code (logging, config, gRPC setup, IDs, broker adapters) in `/pkg`.
- **Boundary enforcement.** Go `internal/` packages per module, plus an import lint rule so modules only import each other's `api/`.
- **Phase 0 scope.** Which contexts are built first, how authoring happens, and which media are supported.
