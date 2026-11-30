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
/services/<service>/
  domain/          aggregates, value objects, domain events (no framework or storage code)
  application/     use cases (commands, queries), event handlers
  infrastructure/  storage adapters, event bus adapter
  api/             the service's public interface; the only thing other services may import
/gateway/          BFF: HTTP routes for reader and creator apps, auth check, aggregation
/contracts/        .proto definitions for service APIs and events
/pkg/              shared Go libraries (logging, config, gRPC, broker adapters)
/app/              composition root: wires all services and the gateway into one process and one container
/web/              reader and creator web apps
```

---

## Services

Five services. Each is one bounded context (except the gateway, which has no domain), runs as a module inside the monolith today, and can become its own deployable later.

```
                 ┌─────────────── Gateway (BFF) ───────────────┐
                 │  reader routes · creator routes · auth check │
                 └──┬──────────┬──────────────┬──────────────┬──┘
                    │          │              │              │
              ┌─────▼───┐ ┌────▼──────┐ ┌─────▼─────┐ ┌──────▼─────┐
              │  User   │ │ Knowledge │ │  Review   │ │  Learning  │
              └─────────┘ └───────────┘ └───────────┘ └────────────┘
```

| Service | Owns | Domain type |
|---|---|---|
| **User** | Identity, login, roles (creator, viewer, reviewer), profiles | Generic |
| **Knowledge** | Cards, media items, decks, tracks, tags, relations, deck relations, all versions (draft to published), traversal APIs | Core |
| **Review** | The verification workflow: submissions, reviewers, decisions, review standard, content audit trail | Core (the moat) |
| **Learning** | Deck sessions, track progress, card completion, time on card, check attempts, recall, spaced checks | Core (outcomes) |
| **Gateway** | One BFF with separate route groups for reader and creator apps; auth check; aggregation across services | No domain logic |

Later, not in scope yet: **Creator** (creator profile, ownership, earnings), **Payouts**, **News**, **Analytics** (outcome metrics, creator ranking).

**Cross-cutting, not a service:** a system audit log (who did what, across all services) is shared middleware in `/pkg`. The content audit trail (who reviewed what and why) belongs to Review.

### User

- **User** — identity, login, profile.
- **Role** — creator, viewer, reviewer. One user can hold several roles. Roles are not called "tags"; tag means a content label.
- Kept deliberately thin; a wrapper around an off-the-shelf identity provider. No learning data lives here.

### Knowledge

Owns all content, **drafts included**: it is the only place content is stored.

Aggregates:

- **Card** — identity + list of **card versions**. A card version holds ordered media items and tags.
- **Deck** — identity + list of **deck versions**. A deck version holds an ordered list of pinned card versions, tags and its checks.
- **Track** — named, ordered list of decks.
- **Relation** — card → card, typed (`requires`, `follows`, `updates / contradicts`).
- **Deck relation** — deck → deck, authored.
- **Tag list** — the fixed, reviewed list of tags.

**Version status:** `draft` → `in review` → `published`, or back to `draft` if rejected. Only Review's decision moves a version to `published`. Published versions are immutable.

Invariants:

- Every non-text media item has a text equivalent.
- A deck version has at least two cards (no single-card decks).
- A deck version pins card versions, never "latest".
- Readers only ever see published versions.
- A deck's card order respects `requires` (hard rule); closure gaps produce warnings (soft rule).
- Each step in a track is a deck relation.
- No `requires` cycles.

Traversal APIs: prerequisites of a card or deck, "builds on" / "leads to", next deck in a track, cards and decks by tag.

### Review

Owns the journey of content from creation to publish, not the content itself.

Aggregates:

- **Submission** — what is sent for review, with its current state and assigned reviewer. Two kinds:
  - **Deck submission** — a deck version **plus every new or changed card version it introduces**, reviewed and approved together as one unit.
  - **Card submission** — a card version edited on its own (outside any deck change).
- **Review decision** — approve or reject, by whom, against which review-standard checklist, with comments.
- **Review standard** — the written checklist that reviewers apply (sources per claim, fact vs opinion, no teasers or padding, text equivalents present).

Every step is recorded, forming the content audit trail.

Rules:

- Only a user with the **reviewer** role can approve or reject a submission.
- At least one reviewer exists at all times.
- **Proposed:** an author cannot approve their own submission.

### Learning

Owns everything a learner does with published content.

Aggregates:

- **Deck session** — one learner, one pinned deck version: completed cards, time on card, finished or not.
- **Track progress** — one learner, one track; derived from deck sessions.
- **Check attempt** — learner, check, answer, correct or not, when.
- **Spaced schedule** — when each learner's checks come back.

Invariants:

- Jumping ahead does not complete skipped cards.
- Going back never undoes completion.
- A session stays on the deck version it started with.
- A deck is complete on Finish deck.
- Recall is computed from check attempts and is separate from completion.

### Gateway

- One BFF, with separate route groups for the reader app and the creator app.
- Verifies the user's identity (via User) on every request, then calls services over gRPC (in-process for now).
- Combines responses, e.g. a deck page = deck version from Knowledge + the learner's session from Learning.
- Holds no domain rules and no data of its own.

---

## Domain events (draft)

| Event | Published by | Consumed by |
|---|---|---|
| `VersionSubmitted` | Knowledge | Review (open a submission) |
| `VersionApproved` / `VersionRejected` | Review | Knowledge (publish, or return to draft) |
| `CardVersionPublished` | Knowledge | Knowledge (notify authors of decks that pin an older version) |
| `DeckVersionPublished` | Knowledge | Learning (register the deck's checks) |
| `CardCompleted` | Learning | Analytics (later) |
| `DeckFinished` | Learning | Learning (offer checks, schedule spaced checks, update track progress) |
| `CheckAnswered` | Learning | Analytics (later) |

---

## Open technical questions

- **Self-review.** If the only reviewer is also the author, should self-approval be allowed (and marked as self-approved), or blocked?
- **Datastore per service.** Knowledge: local files (git) or a graph database. Learning: per-learner event data (relational fits). User and Review: small, relational.
- **SQS or Kafka.** Which broker for domain events once services are split.
- **Boundary enforcement.** Go `internal/` packages per service, plus an import lint rule so services only import each other's `api/`.
- **Phase 0 scope.** Which services are built first, how authoring happens, and which media are supported.
