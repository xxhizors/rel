import { create } from "@bufbuild/protobuf";
import { DeckReaderWidgetSchema } from "@rel/contracts/gateway/v1/screens_pb";
import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { openScreen } from "../test-helpers";
import { DeckReaderWidget } from "./DeckReaderWidget";

// Stand-in for Next's router: search params follow history.replaceState, as
// they do in the app.
let search = new URLSearchParams();
const push = vi.fn();
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push }),
  useSearchParams: () => search,
}));

const card = (id: string, text: string) => ({
  cardId: id,
  version: 1,
  mediaItems: [{ id: "t", content: { case: "text" as const, value: { markdown: text } } }],
});

const widget = create(DeckReaderWidgetSchema, {
  deckId: "d1",
  title: "Replication basics",
  cards: [card("c1", "First idea"), card("c2", "Second idea"), card("c3", "Third idea")],
  finish: openScreen("deck_finish", { deck_id: "d1" }),
  close: openScreen("home"),
});

describe("DeckReaderWidget", () => {
  beforeEach(() => {
    search = new URLSearchParams();
    push.mockReset();
    window.history.replaceState(null, "", "/decks/d1");
  });

  it("opens on the card in the URL", () => {
    search = new URLSearchParams("card=2");
    render(<DeckReaderWidget widget={widget} />);
    expect(screen.getByText("Second idea")).toBeTruthy();
    expect(screen.getByText("2 of 3")).toBeTruthy();
    expect(screen.getByRole("progressbar").getAttribute("aria-valuenow")).toBe("2");
  });

  it("Next card moves the position in the URL", async () => {
    render(<DeckReaderWidget widget={widget} />);
    expect((screen.getByRole("button", { name: "Back" }) as HTMLButtonElement).disabled).toBe(true);
    await userEvent.click(screen.getByRole("button", { name: "Next card" }));
    expect(window.location.search).toBe("?card=2");
  });

  it("arrow keys move between cards", () => {
    search = new URLSearchParams("card=2");
    render(<DeckReaderWidget widget={widget} />);
    act(() => void window.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft" })));
    expect(window.location.search).toBe("?card=1");
  });

  it("the last card offers Finish deck", () => {
    search = new URLSearchParams("card=3");
    render(<DeckReaderWidget widget={widget} />);
    expect(screen.queryByRole("button", { name: "Next card" })).toBeNull();
    expect(screen.getByRole("link", { name: "Finish deck" }).getAttribute("href")).toBe("/decks/d1/finish");
  });

  it("close goes home", () => {
    render(<DeckReaderWidget widget={widget} />);
    expect(screen.getByRole("link", { name: "Close deck" }).getAttribute("href")).toBe("/");
  });

  it("hides the bottom bar while a question is being written", async () => {
    const withAsk = create(DeckReaderWidgetSchema, {
      deckId: widget.deckId, title: widget.title, cards: widget.cards, finish: widget.finish, close: widget.close,
      ask: { label: "Ask about this card", shareLabel: "Ask in my AI app", maxLength: 500 },
    });
    render(<DeckReaderWidget widget={withAsk} />);
    expect(screen.getByRole("navigation", { name: "Cards" })).toBeTruthy();

    await userEvent.click(screen.getByRole("button", { name: "Ask about this card" }));
    expect(screen.queryByRole("navigation", { name: "Cards" })).toBeNull();

    await userEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.getByRole("navigation", { name: "Cards" })).toBeTruthy();
  });

  it("shows a card's further reading as links to decks", () => {
    const withLink = create(DeckReaderWidgetSchema, {
      deckId: widget.deckId, title: widget.title, finish: widget.finish, close: widget.close,
      cards: [{ ...card("c1", "First idea"), furtherReading: [{ label: "India's 2026 delimitation bills", action: openScreen("deck", { deck_id: "bills" }) }] }],
    });
    render(<DeckReaderWidget widget={withLink} />);
    const nav = screen.getByRole("navigation", { name: "Further reading" });
    expect(nav.querySelector("a")?.getAttribute("href")).toBe("/decks/bills");
    expect(nav.textContent).toContain("India's 2026 delimitation bills");
  });
});
