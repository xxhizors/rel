# REL — Frontend design

> Living document. Draft. Terms come from the ubiquitous language in [project.md](project.md); backend details are in [technical.md](technical.md).

---

## Goal for this phase: browse and read decks

A learner opens REL on their phone, browses published decks on a home screen of deck thumbnails, opens one, and reads it card by card to the end. Not yet: login, saved progress, recorded checks, authoring.

Done when:

- the **home screen** shows one row per top-level track (its parts in order; a nested track is one tile), then the decks that are in no track;
- tapping a thumbnail opens the **deck**, which reads card by card to a finish screen;
- every media template renders: text (restricted Markdown), image, video, audio, interactive, diagram (Mermaid);
- **every screen's layout comes from the gateway** (server-driven), so most changes need no app release;
- it works one-handed on a phone and still reads well on a desktop, and a deck link opens directly on any device.

---

## Decisions

| Decision | Choice |
|---|---|
| Web framework | **Next.js** (App Router) for both the viewer and the dashboard |
| Native app | React Native only if PWA performance is not good enough; code split so the data layer is reusable |
| Transport | **Connect-RPC** through the gateway, typed from `.proto` |
| Layout | **Server-driven**: the gateway sends screens made of widgets; apps render them |
| Login | Not in this phase: published decks are readable without an account |
| Media URLs | Short-lived presigned S3 URLs from the gateway, **served through the viewer** (`/media?u=…`): the Next.js server fetches the signed URL and streams the file, so browsers never need to reach storage (a phone behind the tunnel reaches only the viewer). The route only fetches URLs under `REL_MEDIA_SOURCE` (storage's assets folder); storage still checks the signature. A CDN in front of storage replaces this later |
| Deck covers | The deck's cover image when it has one (title over a scrim); otherwise a generated cover (title on a colour from the first tag). A track tile uses its first deck's cover |
| Home shelves | One row per top-level track, then "More decks" (tag shelves later). Pinned tracks come first (`REL_HOME_PINNED_TRACKS`, track titles, default `What is REL?`); the rest follow in publishing order |
| Widget compatibility | The app sends a **single widget catalogue version**; the gateway uses it to send fallbacks to older apps |
| Analytics | Later; widgets already carry stable ids for it |

---

## Apps

| App | Folder | Stack | Status |
|---|---|---|---|
| **Viewer** (learners) | `/app` | Next.js + TypeScript, mobile-first, installable PWA | **This phase** |
| **Dashboard** (creators, reviewers) | `/dashboard` | Next.js + TypeScript | Later |
| **Native app** (if needed) | `/mobile` | React Native | Only if PWA performance is not good enough |

### Keeping a React Native app possible

- **Portable (no Next.js, no DOM)**, in `/packages/core`: generated API types and client, data hooks, view models, formatting, the widget catalogue's types and the Markdown allowlist settings.
- **Web-only**, in each app: routing, server components, and the widget and media components themselves.

A native app would reuse `/packages/core` and implement the same widgets with native components (e.g. a React Native Markdown renderer, Mermaid inside a WebView). Server-driven layouts matter most there: a native app release goes through app-store review, while the web viewer deploys in minutes.

**When to decide:** after real use on mid-range phones. Signals: slow card transitions or swipes, janky video, poor offline behaviour, or needing native features (reliable iOS push notifications, background audio).

---

## Server-driven layouts

The gateway decides **what is on each screen and in what order**; the apps only know **how to draw each widget**. Adding a shelf, reordering the home screen, changing a thumbnail's text, adding a banner or a "Test yourself" section is a gateway change, not an app release. Only a **new kind of widget** needs an app release.

```
Gateway                                              App
GetScreen("home") ──▶ Screen                          renders each widget in order
                       ├─ HeaderWidget  "REL"         ──▶ <HeaderWidget/>
                       ├─ ShelfWidget   "Replication" ──▶ <ShelfWidget/> → <DeckThumbnail/> …
                       └─ ShelfWidget   "Consistency" ──▶ <ShelfWidget/> → …
```

### Contract

Screens and widgets are defined in `.proto` (`contracts/proto/rel/gateway/v1/screens.proto`), so both sides are type-checked and the TypeScript types are generated:

```proto
service ReaderService {
  // GetScreen returns a screen's layout and content. name: "home", "deck",
  // "deck_finish"; params: e.g. deck_id.
  rpc GetScreen(GetScreenRequest) returns (GetScreenResponse);
}

message Screen {
  string name = 1;
  string title = 2;          // browser tab / navigation title
  repeated Widget widgets = 3; // drawn top to bottom
}

message Widget {
  string id = 1;             // stable within the screen (keys, analytics later)
  oneof kind {
    HeaderWidget header = 10;
    ShelfWidget shelf = 11;
    TextWidget text = 12;            // restricted Markdown, same allowlist as cards
    DeckReaderWidget deck_reader = 13;
    FinishWidget finish = 14;
    EmptyStateWidget empty_state = 15;
  }
}
```

### Widget catalogue (first cut)

| Widget | Shows | Used on |
|---|---|---|
| `HeaderWidget` | Title, optional subtitle, optional back action | track, finish (home has none: the app bar says REL) |
| `ShelfWidget` | Shelf title, a row of `DeckThumbnail`s and `TrackThumbnail`s scrolling sideways, an optional **title_action** (the title opens the collection, e.g. the track's list), and an optional **more** button ("See all 5 parts") drawn as the row's last tile, sent only when the row doesn't already show every part | home |
| `TrackThumbnail` (inside a shelf) | A track as one tile: title, deeper stacked cover, facts ("Part 2", "2 decks", "10 min"), action | home |
| `StepListWidget` | A track's parts, numbered, each with facts and an action; nested tracks marked | track |
| `DeckThumbnail` (inside a shelf) | Title, cover (generated colour or image URL), a list of short facts (e.g. "6 cards", "9 min"), tags, and an action | home |
| `TextWidget` | A block of restricted Markdown | anywhere (e.g. an announcement) |
| `DeckReaderWidget` | The whole deck: title, cards in order (media items, with media URLs). The app runs card-by-card reading inside it (position, progress, next/back, swipe). Optional **ask** config: each card offers "Ask about this card"; the question is recorded and the card's text plus the question is shared to the reader's own AI app (share sheet, or copied). The wording comes from the server. | deck |
| `FinishWidget` | "You finished …", up to 3 optional "Test yourself" questions (the deck's own first, then card checks spread across the deck), next actions | deck_finish |
| `EmptyStateWidget` | A message and an optional action | any screen with nothing to show |

**Thumbnail facts are a list of strings**, not fixed fields, so what a thumbnail shows (estimated time, progress "3 of 6", "Part 2 of Distributed systems", "New") can change on the server alone.

### Actions

Widgets never hard-code navigation; they carry an **action** the app performs:

| Action | Does |
|---|---|
| `OpenScreen{name, params}` | Navigate to a server screen (e.g. `deck` with `deck_id`) |
| `OpenURL{url}` | Open an external http(s) link |

App routes map one-to-one to screens: `/` → `home`, `/tracks/[trackId]` → `track`, `/decks/[deckId]` → `deck`, `/decks/[deckId]/finish` → `deck_finish`. A deck read as part of a track keeps it in the query (`?track=`): closing returns to the track, and the finish screen offers **Next: <next deck>** (nested tracks flattened). The card number stays in the URL (`/decks/[deckId]?card=3`) so reloads and shared links land on the same card.

### Compatibility rules

- **Unknown widgets are skipped**, never an error: an older app ignores widgets it does not know. Unknown actions disable the tap.
- **The app tells the gateway what it supports** with a single **widget catalogue version** (a number that goes up whenever the app learns a new widget kind), sent with its app version in the `x-rel-client` header: `catalogue=1; app=web@0.1.0`. A missing or unreadable catalogue counts as 1. The gateway sends a fallback (or omits a widget) when the app's catalogue is older than a widget needs. Essential for a native app that users do not update.
- **Widgets are additive**: fields are only ever added; a widget whose meaning changes becomes a new widget type.

### Where screens are defined

- **Now:** in gateway code (one builder per screen: `home` builds one row per top-level track showing its first 4 parts, a title linking to the track's list and, past 4 parts, a "See all" tile, then decks in no track). A layout change is a backend deploy, never an app release.
- **Later:** screen definitions stored as data and edited from the dashboard (e.g. curated shelves, banners), so many changes need no deploy at all.

### What stays in the app

- **Card content** is not laid out by widgets: a card is its media items, rendered by the media components (below). Card content is already data.
- **Reading mechanics** inside `DeckReaderWidget`: position, progress bar, next/back, swipe, keyboard.
- **The app bar** (`AppHeader`) on every screen: REL on the left goes home; the middle and right are the screen's own (the reader puts the deck title, "3 of 8" and its progress bar there). It is chrome, not a widget, so it has room for app-wide features later (search, profile).
- **Design tokens** (colours, spacing, type scale) live in the app, so every widget looks consistent; the server says *what*, not *how it looks*.

---

## How the apps talk to the backend

```
Browser ──▶ Next.js server ──Connect (HTTP)──▶ Gateway (BFF) ──gRPC──▶ Knowledge service
   │          (server components)                · screens & widgets     (in-process today)
   └─────────────Connect (HTTP)────────────────▶ · media URLs
     (client components, when needed)            · auth (later)
```

- The gateway serves `ReaderService` with `connect-go`; the Next.js server and the browser call it with a generated TypeScript client (`@connectrpc/connect` + `@bufbuild/protobuf`, generated by `buf`).
- **Server components fetch the screen** and render it, so the first screen arrives already drawn (fast on phones, good for shared links). Client components handle interaction (card navigation, swipe, expanding transcripts).
- How content was created (`Generation`) is never sent to readers.

---

## Backend work this phase needs

1. **Gateway module** (`/gateway`): Connect server for `ReaderService.GetScreen`; screen builders for `home`, `deck`, `deck_finish`; CORS for the apps' origins. Wired into `cmd/rel`.
2. **Screen contract** (`screens.proto`): screens, widgets, actions; TypeScript generation added to `buf.gen.yaml`.
3. **Thumbnail facts:** card count and estimated time per deck (each card's creator override, or an estimate from its media items; see technical.md, "Estimated time"); shelves grouped by tag in tag-list order.
4. **Media URLs:** the gateway resolves each asset id to a short-lived presigned download URL. Published media never changes, so URLs can be cached.

The seeded deck uses only text and a diagram, so media URLs can follow right after the first screens work.

---

## Repository layout (frontend)

```
/packages/
  contracts-ts/   TypeScript generated from .proto (buf); not edited by hand
  core/           portable: Connect client setup, data hooks, view models, formatting
/app/             Next.js viewer
  app/                      App Router: each route fetches its screen
    page.tsx                         → GetScreen("home")
    decks/[deckId]/page.tsx          → GetScreen("deck", {deck_id})
    decks/[deckId]/finish/page.tsx   → GetScreen("deck_finish", {deck_id})
  components/
    screen/     ScreenView (draws widgets in order), WidgetView (registry: widget kind → component), runAction
    widgets/    HeaderWidget, ShelfWidget, DeckThumbnail, GeneratedCover, TextWidget,
                DeckReaderWidget (CardView, ProgressBar, CardNav), FinishWidget, EmptyStateWidget
    media/      MediaItemView (switch on type), TextItem, ImageItem, VideoItem,
                AudioItem, InteractiveItem, DiagramItem
    ui/         Button, Skeleton, ErrorState
  public/       manifest.webmanifest, icons (PWA)
/dashboard/       Next.js dashboard (later)
```

A pnpm workspace ties `/packages`, `/app` and `/dashboard` together. Styling: Tailwind CSS, mobile-first, with design tokens in one place (`app/app/globals.css`).

### Running the viewer

```
docker compose up -d && go run ./cmd/rel     # backend: gRPC :9090, gateway :8080
go run ./cmd/seed                            # once: sample deck
corepack pnpm install                        # pnpm via corepack, nothing global
corepack pnpm dev                            # viewer on http://localhost:3000
```

- `corepack pnpm gen` regenerates Go and TypeScript from `contracts/proto` (needs `pnpm install` first: the TypeScript plugin lives in `packages/contracts-ts`).
- Tests: `corepack pnpm test` (core + components, Vitest); `cd app && npx playwright test` (end to end, needs the backend and seed).
- The Next.js server calls the gateway at `REL_GATEWAY_URL` (default `http://localhost:8080`).

### Look

Study cards on a desk: cool grey-green paper, pine ink, one signal blue for progress and actions. Literata (a serif made for screen reading) for card text and titles; Atkinson Hyperlegible Next for the interface. Deck thumbnails are drawn as a small **stack of cards**; the reader's progress bar has **one segment per card**. Light and dark follow the system.

---

## Screens in this phase

### Home

```
┌──────────────────────────────┐
│ REL                          │   app bar (no HeaderWidget)
│                              │
│ Learn the REL frontend       │   ShelfWidget (one per top-level track)
│ ┌──────┐ ┌──────┐┐┐ ┌──────┐ │   parts in order, scrolling sideways
│ │How   │ │React ││││ │Proto-│ │   a nested track is one deeper-stacked tile
│ │the   │ │and   ││││ │buf   │ │
│ │REL … │ │Next  ││││ │      │ │
│ └──────┘ └──────┘┘┘ └──────┘ │
│ Part 1   Part 2     Part 3   │   facts from the server
│ 8 cards  2 decks    6 cards  │
│                              │
│ More decks                   │   decks in no track
│ ┌──────┐                     │
│ │ …    │                     │
│ └──────┘                     │
└──────────────────────────────┘
```

### Track (StepListWidget)

The track's parts as a numbered list, like a series' episodes: number, title, facts ("8 cards · 6 min", or "Track · 2 decks" for a nested track). A deck opens with the track as context; a nested track opens its own list.

- A deck appears on every shelf of its tags. Later shelves: "Continue reading" (Learning), tracks, curated collections — all server-side.
- **Calm by design**, even with a browse layout borrowed from streaming apps: no autoplaying previews, no "because you watched" engagement loops, a finite page, nothing that rewards time spent over decks finished.

### Deck (DeckReaderWidget)

```
┌──────────────────────────────┐
│ ← Replication basics   3 / 6 │   back to home, title, position
│ ██████████░░░░░░░░░░░░░░░░░░ │   progress bar
│                              │
│  ## Should the leader wait   │   card: media items top to bottom
│  for followers before …?     │
│                              │
│  With synchronous            │
│  replication the leader …    │
│                              │
│  **Example:** PostgreSQL …   │
│                              │
├──────────────────────────────┤
│  ‹ Back          Next card › │   bottom bar, thumb-reachable
└──────────────────────────────┘
```

- One card per screen, scrolling within the card if it is long.
- Next / Back in a bottom bar; swipe left/right; arrow keys on desktop.
- On the last card, "Next card" becomes **"Finish deck"**, which opens the `deck_finish` screen.
- Desktop: centred, about 65 characters per line.
- Progress is not saved in this phase; it returns with the Learning service.

### Finish (FinishWidget)

"You finished Replication basics", the deck's checks as optional "Test yourself" questions with hidden answers (not recorded yet), and actions back to the home screen.

---

## Rendering media items

Inside `DeckReaderWidget`, one component per template, chosen by `MediaItemView` from the item's `type`:

| Template | Renders as | Accessibility |
|---|---|---|
| text | Markdown via `react-markdown`, configured with **the same allowlist as the backend**: `##`/`###`, emphasis, code, fenced code, lists, blockquotes, http(s) links. Raw HTML disabled. Links open in a new tab. | Semantic headings and lists |
| image | `<img loading="lazy">` from the asset URL (presigned and of unknown size, so not `next/image` optimisation), caption below | `alt` from `Alt` |
| video | `<video controls preload="metadata">`, poster if present, caption below | Transcript in an expandable section |
| audio | `<audio controls>` | Transcript in an expandable section |
| interactive | Sandboxed `<iframe sandbox="allow-scripts">` | `Description` shown above it |
| diagram | **Mermaid**, loaded only when a card has a diagram, rendered to SVG in strict security mode | `Alt` as the accessible label |

Unknown media types render a small "This content needs a newer version of the app" note instead of failing (same rule as unknown widgets).

---

## Quality bar

- **Accessibility:** keyboard navigation, visible focus, semantic HTML, text equivalents for every non-text item, WCAG AA contrast, respects reduced motion.
- **Performance:** first screen visible fast on a mid-range phone over 4G (server-rendered); Mermaid and media players loaded only when needed. These measurements also decide whether a React Native app is needed.
- **Tests:**
  - every widget and media component (Vitest + Testing Library), including the Markdown allowlist (raw HTML and images must not render) and **unknown widget kinds being skipped**;
  - gateway screen builders (Go table tests: home shelves by tag, facts, fallbacks for old clients);
  - one end-to-end test (Playwright): home → open the seeded deck → read to the finish screen.

---

## Open questions

_None for this phase._
