import { create } from "@bufbuild/protobuf";
import { DeckReaderWidgetSchema } from "@rel/contracts/gateway/v1/screens_pb";
import { act, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { openScreen } from "../test-helpers";
import { DeckReaderWidget } from "./DeckReaderWidget";

// Stand-in for Next's router: search params follow history.replaceState, as
// they do in the app.
let search = new URLSearchParams();
const push = vi.fn();
const sendProgress = vi.fn(async (_p: unknown) => undefined);
vi.mock("@/lib/progress", async (original) => ({
  ...(await original<typeof import("@/lib/progress")>()),
  sendProgress: (p: unknown) => sendProgress(p),
}));
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push }),
  useSearchParams: () => search,
}));

const card = (id: string, text: string) => ({
  cardId: id,
  version: 1,
  mediaItems: [{ id: "t", content: { case: "text" as const, value: { markdown: text } } }],
});

const text = (id: string, markdown: string) => ({ id, content: { case: "text" as const, value: { markdown } } });

const base = {
  deckId: "d1",
  title: "Replication basics",
  finish: openScreen("deck_finish", { deck_id: "d1" }),
  close: openScreen("home"),
};
const widget = create(DeckReaderWidgetSchema, {
  ...base,
  cards: [card("c1", "First idea"), card("c2", "Second idea"), card("c3", "Third idea")],
});
const withAsk = create(DeckReaderWidgetSchema, {
  ...base,
  cards: widget.cards,
  ask: { label: "Ask about this card", shareLabel: "Ask in my AI app", maxLength: 500 },
});

describe("DeckReaderWidget", () => {
  beforeEach(() => {
    search = new URLSearchParams();
    push.mockReset();
    sendProgress.mockClear();
    window.history.replaceState(null, "", "/decks/d1");
  });

  it("without a card in the URL, opens where the reader left off", () => {
    render(<DeckReaderWidget widget={create(DeckReaderWidgetSchema, { ...base, cards: widget.cards, startIndex: 1 })} />);
    expect(screen.getByText("Second idea")).toBeTruthy();
    expect(sendProgress).toHaveBeenCalledWith(expect.objectContaining({ deckId: "d1", cardId: "c2", cardIds: ["c1", "c2", "c3"], finish: false }));
  });

  it("reports every card passed, even when turns come faster than renders", () => {
    render(<DeckReaderWidget widget={widget} />);
    fireEvent.keyDown(window, { key: "ArrowRight" });
    fireEvent.keyDown(window, { key: "ArrowRight" });
    expect(sendProgress.mock.calls.map(([p]) => (p as { cardId: string }).cardId)).toEqual(["c1", "c2", "c3"]);
  });

  it("finishing on the last card records the finish before leaving", () => {
    search = new URLSearchParams("card=3");
    render(<DeckReaderWidget widget={widget} />);
    fireEvent.keyDown(window, { key: "ArrowRight" });
    expect(sendProgress).toHaveBeenLastCalledWith(expect.objectContaining({ cardId: "c3", finish: true }));
    expect(push).toHaveBeenCalledWith("/decks/d1/finish");
  });

  it("opens on the card in the URL", () => {
    search = new URLSearchParams("card=2");
    render(<DeckReaderWidget widget={widget} />);
    expect(screen.getByText("Second idea")).toBeTruthy();
    expect(screen.getByText("2 of 3")).toBeTruthy();
    expect(screen.getByRole("progressbar").getAttribute("aria-valuenow")).toBe("2");
  });

  it("tapping the right side goes forward, the left side back", () => {
    const { unmount } = render(<DeckReaderWidget widget={widget} />);
    fireEvent.click(screen.getByRole("main"), { clientX: window.innerWidth - 10, clientY: 200 });
    expect(window.location.search).toBe("?card=2");
    unmount();

    search = new URLSearchParams("card=2");
    render(<DeckReaderWidget widget={widget} />);
    fireEvent.click(screen.getByRole("main"), { clientX: 5, clientY: 200 });
    expect(window.location.search).toBe("?card=1");
  });

  it("taps on links and buttons don't turn the page", async () => {
    render(<DeckReaderWidget widget={withAsk} />);
    await userEvent.click(screen.getByRole("button", { name: "Ask about this card" }));
    expect(window.location.search).toBe("");
  });

  it("arrow keys move between cards", () => {
    search = new URLSearchParams("card=2");
    render(<DeckReaderWidget widget={widget} />);
    act(() => void window.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft" })));
    expect(window.location.search).toBe("?card=1");
  });

  it("going back from the first card leaves the deck the way close does", () => {
    const back = { label: "Tech news", action: openScreen("deck", { deck_id: "tech", card: "4" }) };
    render(<DeckReaderWidget widget={create(DeckReaderWidgetSchema, { ...base, close: back.action, back, cards: widget.cards })} />);
    fireEvent.click(screen.getByRole("button", { name: "Back" }));
    expect(push).toHaveBeenLastCalledWith("/decks/tech?card=4");
    act(() => void window.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft" })));
    expect(push).toHaveBeenCalledTimes(2);
  });

  it("a left tap on the first card of a deck opened on its own goes home", () => {
    render(<DeckReaderWidget widget={widget} />);
    fireEvent.click(screen.getByRole("main"), { clientX: 5, clientY: 300 });
    expect(push).toHaveBeenLastCalledWith("/");
  });

  it("the last screen offers Finish deck", () => {
    search = new URLSearchParams("card=3");
    render(<DeckReaderWidget widget={widget} />);
    expect(screen.queryByRole("button", { name: "Next" })).toBeNull();
    expect(screen.getByRole("link", { name: "Finish deck" }).getAttribute("href")).toBe("/decks/d1/finish");
  });

  it("the header goes home, and the deck title closes the deck", () => {
    render(<DeckReaderWidget widget={{ ...widget, close: openScreen("track", { track_id: "t1" }) } as typeof widget} />);
    expect(screen.getByRole("link", { name: "Home" }).getAttribute("href")).toBe("/");
    expect(screen.getByRole("link", { name: "Close deck" }).getAttribute("href")).toBe("/tracks/t1");
    expect(screen.getByRole("heading", { level: 1, name: "Replication basics" })).toBeTruthy();
  });

  it("keeps sources folded away until asked", async () => {
    const cited = create(DeckReaderWidgetSchema, {
      ...base,
      cards: [{ ...card("c1", "First idea"), citations: [{ sourceId: "s", sourceTitle: "PRS", locator: "Clause 3" }] }],
    });
    render(<DeckReaderWidget widget={cited} />);
    const details = screen.getByText("Sources (1)").closest("details")!;
    expect(details.open).toBe(false);
    await userEvent.click(screen.getByText("Sources (1)"));
    expect(details.open).toBe(true);
    expect(window.location.search).toBe("");
  });

  it("doesn't turn the page while a question is being written", async () => {
    render(<DeckReaderWidget widget={withAsk} />);
    await userEvent.click(screen.getByRole("button", { name: "Ask about this card" }));
    expect((screen.getByRole("button", { name: "Next" }) as HTMLButtonElement).disabled).toBe(true);
    act(() => void window.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight" })));
    expect(window.location.search).toBe("");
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

  it("opened from further reading, leads back to the card it came from", () => {
    const back = { label: "Tech news", action: openScreen("deck", { deck_id: "tech", card: "4", from: "x.1" }) };
    render(<DeckReaderWidget widget={create(DeckReaderWidgetSchema, { ...base, close: back.action, back, cards: widget.cards })} />);
    const link = screen.getByRole("link", { name: "Back to Tech news" });
    expect(link.getAttribute("href")).toBe("/decks/tech?card=4&from=x.1");
    expect(screen.getByRole("link", { name: "Close deck" }).getAttribute("href")).toBe("/decks/tech?card=4&from=x.1");
  });

  it("without a way back, shows no breadcrumb", () => {
    render(<DeckReaderWidget widget={widget} />);
    expect(screen.queryByRole("link", { name: /^Back to/ })).toBeNull();
  });

  it("lists the deck's cards by headline and goes to the one picked", async () => {
    const outlined = create(DeckReaderWidgetSchema, {
      ...base,
      cards: [
        { ...card("c1", "First idea"), headline: "Markets rise" },
        { ...card("c2", "Second idea"), headline: "Rupee firms", furtherReading: [{ label: "The rupee", action: openScreen("deck", { deck_id: "r" }) }] },
        card("c3", "Third idea"),
      ],
    });
    search = new URLSearchParams("card=2");
    render(<DeckReaderWidget widget={outlined} />);
    await userEvent.click(screen.getByRole("button", { name: "Card 2 of 3. Show all cards" }));
    const dialog = screen.getByRole("dialog");
    const items = Array.from(dialog.querySelectorAll("li button")).map((b) => b.getAttribute("aria-label"));
    expect(items).toEqual(["Card 1, Markets rise, Read", "Card 2, Rupee firms, You are here, has further reading", "Card 3, Card 3"]);
    // Arrow keys don't turn the page under the list.
    act(() => void window.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight" })));
    expect(window.location.search).toBe("");
    await userEvent.click(screen.getByRole("button", { name: "Card 3, Card 3" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(window.location.search).toBe("?card=3");
  });

  it("closes the list with Escape", async () => {
    render(<DeckReaderWidget widget={widget} />);
    await userEvent.click(screen.getByRole("button", { name: "Show all cards" }));
    expect(screen.getByRole("dialog")).toBeTruthy();
    await userEvent.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("marks cards with further reading on the progress bar", () => {
    const marked = create(DeckReaderWidgetSchema, {
      ...base,
      cards: [card("c1", "a"), { ...card("c2", "b"), furtherReading: [{ label: "More", action: openScreen("deck", { deck_id: "m" }) }] }],
    });
    const { container } = render(<DeckReaderWidget widget={marked} />);
    const dots = container.querySelectorAll("[role=progressbar] [data-further]");
    expect(dots.length).toBe(1);
  });
});
