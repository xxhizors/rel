import { create } from "@bufbuild/protobuf";
import { ShelfWidgetSchema, StepListWidgetSchema } from "@rel/contracts/gateway/v1/screens_pb";
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { openScreen } from "../test-helpers";
import { ShelfWidget } from "./ShelfWidget";
import { StepListWidget } from "./StepListWidget";

describe("ShelfWidget", () => {
  it("draws decks and tracks in order, and skips item kinds it does not know", () => {
    render(
      <ShelfWidget
        widget={create(ShelfWidgetSchema, {
          title: "Learn the REL frontend",
          items: [
            { kind: { case: "deck", value: { deckId: "d1", title: "Overview", facts: ["Part 1", "8 cards", "6 min"], action: openScreen("deck", { deck_id: "d1", track_id: "t1" }) } } },
            { kind: { case: "track", value: { trackId: "t2", title: "React and Next.js", facts: ["Part 2", "2 decks", "10 min"], action: openScreen("track", { track_id: "t2" }) } } },
            {}, // from a newer catalogue
          ],
        })}
      />,
    );
    const links = screen.getAllByRole("link");
    expect(links.map((l) => l.getAttribute("href"))).toEqual(["/decks/d1?track=t1", "/tracks/t2"]);
    expect(screen.getByRole("link", { name: "React and Next.js, Part 2, 2 decks, 10 min" })).toBeTruthy();
  });
});

describe("ShelfWidget see all", () => {
  it("ends the row with a See all tile and makes the title open the collection", () => {
    render(
      <ShelfWidget
        widget={create(ShelfWidgetSchema, {
          title: "Learn the REL frontend",
          items: [{ kind: { case: "deck", value: { deckId: "d1", title: "Overview", action: openScreen("deck", { deck_id: "d1" }) } } }],
          more: { label: "See all 5 parts", action: openScreen("track", { track_id: "t1" }) },
          titleAction: openScreen("track", { track_id: "t1" }),
        })}
      />,
    );
    expect(screen.getByRole("link", { name: "See all 5 parts" }).getAttribute("href")).toBe("/tracks/t1");
    expect(screen.getByRole("link", { name: /^Learn the REL frontend/ }).getAttribute("href")).toBe("/tracks/t1");
    const links = screen.getAllByRole("link");
    expect(links[links.length - 1]!.textContent).toContain("See all 5 parts");
  });

  it("links the title without a See all tile when the row shows every part", () => {
    render(
      <ShelfWidget
        widget={create(ShelfWidgetSchema, {
          title: "What is REL?",
          items: [{ kind: { case: "deck", value: { deckId: "d1", title: "What REL is", action: openScreen("deck", { deck_id: "d1" }) } } }],
          titleAction: openScreen("track", { track_id: "t9" }),
        })}
      />,
    );
    expect(screen.getByRole("link", { name: /^What is REL\?/ }).getAttribute("href")).toBe("/tracks/t9");
    expect(screen.queryByRole("link", { name: /^See all/ })).toBeNull();
  });

  it("has no See all tile when the shelf has no collection", () => {
    render(<ShelfWidget widget={create(ShelfWidgetSchema, { title: "More decks", items: [] })} />);
    expect(screen.queryByRole("link")).toBeNull();
  });
});

describe("StepListWidget", () => {
  it("numbers the parts and marks nested tracks", () => {
    render(
      <StepListWidget
        widget={create(StepListWidgetSchema, {
          steps: [
            { number: 1, title: "Overview", facts: ["8 cards"], action: openScreen("deck", { deck_id: "d1", track_id: "t1" }) },
            { number: 2, title: "React and Next.js", facts: ["2 decks"], isTrack: true, action: openScreen("track", { track_id: "t2" }) },
          ],
        })}
      />,
    );
    const items = screen.getAllByRole("listitem");
    expect(items).toHaveLength(2);
    expect(screen.getByRole("link", { name: "Part 2, React and Next.js, 2 decks" }).getAttribute("href")).toBe("/tracks/t2");
    expect(items[1]!.textContent).toContain("Track");
    expect(items[0]!.textContent).not.toContain("Track");
  });
});

describe("read marks", () => {
  it("says what the reader has read on tiles and steps", () => {
    render(
      <ShelfWidget
        widget={create(ShelfWidgetSchema, {
          title: "Continue reading",
          items: [
            { kind: { case: "deck", value: { deckId: "d1", title: "Overview", facts: ["8 cards"], readState: { inProgress: true, done: 3, total: 8, label: "3 of 8 read" }, action: openScreen("deck", { deck_id: "d1" }) } } },
            { kind: { case: "deck", value: { deckId: "d2", title: "Basics", facts: ["5 cards"], readState: { read: true, label: "Read" }, action: openScreen("deck", { deck_id: "d2" }) } } },
            { kind: { case: "deck", value: { deckId: "d3", title: "Next", facts: ["4 cards"], action: openScreen("deck", { deck_id: "d3" }) } } },
          ],
        })}
      />,
    );
    expect(screen.getByRole("link", { name: "Overview, 3 of 8 read, 8 cards" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "Basics, Read, 5 cards" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "Next, 4 cards" })).toBeTruthy();

    render(
      <StepListWidget
        widget={create(StepListWidgetSchema, {
          steps: [{ number: 1, title: "Overview", facts: ["8 cards"], readState: { read: true, label: "Read" }, action: openScreen("deck", { deck_id: "d1" }) }],
        })}
      />,
    );
    expect(screen.getByRole("link", { name: "Part 1, Overview, Read, 8 cards" })).toBeTruthy();
  });
});

describe("HeaderWidget action", () => {
  it("offers the track's next part", async () => {
    const { HeaderWidget } = await import("./HeaderWidget");
    const { HeaderWidgetSchema } = await import("@rel/contracts/gateway/v1/screens_pb");
    render(
      <HeaderWidget
        widget={create(HeaderWidgetSchema, {
          title: "Replication",
          subtitle: "2 parts · 3 min · 1 of 2 read",
          action: { label: "Continue: Lag", action: openScreen("deck", { deck_id: "r2", track_id: "series" }) },
        })}
      />,
    );
    expect(screen.getByRole("link", { name: "Continue: Lag" }).getAttribute("href")).toBe("/decks/r2?track=series");
  });
});
