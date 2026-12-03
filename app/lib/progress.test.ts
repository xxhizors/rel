import { afterEach, describe, expect, it, vi } from "vitest";
import { CardClock, sendProgress } from "./progress";

describe("CardClock", () => {
  it("counts only visible time on a card", () => {
    const c = new CardClock();
    const t0 = Date.now();
    c.hidden(t0 + 10_000);
    c.visible(t0 + 70_000); // a minute in the background
    expect(c.lap(t0 + 75_000)).toBe(15);
    expect(c.lap(t0 + 80_000)).toBe(5);
  });
});

describe("sendProgress", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("sends at once, outliving the page, and swallows failures", async () => {
    const fetch = vi.fn(async () => {
      throw new Error("offline");
    });
    vi.stubGlobal("fetch", fetch);
    await sendProgress({ deckId: "d1", deckVersion: 1, cardIds: ["c1"], cardId: "c1", secondsOnCard: 0 });
    expect(fetch).toHaveBeenCalledWith("/api/progress", expect.objectContaining({ keepalive: true, method: "POST" }));
  });
});
