import { beforeEach, describe, expect, it, vi } from "vitest";
import { addLater, closeInner, openInner, parseLater, withLater } from "./inner";

const router = () => ({ push: vi.fn(), replace: vi.fn(), back: vi.fn() });

describe("decks read over a deck", () => {
  beforeEach(() => window.history.replaceState(null, "", "/decks/d1?card=4"));

  it("closing a sheet this page opened goes back through history", () => {
    const r = router();
    openInner(r, "x");
    expect(r.push).toHaveBeenCalledWith("/decks/d1?card=4&inner=x", { scroll: false });
    window.history.replaceState(null, "", "/decks/d1?card=4&inner=x&inner_card=3");
    closeInner(r);
    expect(r.back).toHaveBeenCalled();
    expect(r.replace).not.toHaveBeenCalled();
  });

  it("closing a sheet the page was opened with drops it from the URL", () => {
    const r = router();
    window.history.replaceState(null, "", "/decks/d1?card=4&inner=y&inner_card=2");
    closeInner(r);
    expect(r.replace).toHaveBeenCalledWith("/decks/d1?card=4", { scroll: false });
    expect(r.back).not.toHaveBeenCalled();
  });
});

describe("decks to read later", () => {
  beforeEach(() => window.history.replaceState(null, "", "/decks/d1?card=2"));

  it("keeps the order chosen, once each", () => {
    addLater("a");
    addLater("b");
    addLater("a");
    expect(parseLater(new URL(window.location.href).searchParams.get("later"))).toEqual(["a", "b"]);
  });

  it("goes onto the finish screen's path", () => {
    expect(withLater("/decks/d1/finish?track=t", ["a", "b"])).toBe("/decks/d1/finish?track=t&later=a%2Cb");
    expect(withLater("/decks/d1/finish", [])).toBe("/decks/d1/finish");
    expect(parseLater("")).toEqual([]);
  });
});
