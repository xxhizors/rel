import { create } from "@bufbuild/protobuf";
import { DeckThumbnailSchema, FinishWidgetSchema } from "@rel/contracts/gateway/v1/screens_pb";
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { openScreen } from "../test-helpers";
import { DeckThumbnail } from "./DeckThumbnail";
import { FinishWidget } from "./FinishWidget";
import { toneClass } from "./GeneratedCover";

describe("DeckThumbnail", () => {
  it("links to the deck and shows the server's facts", () => {
    render(
      <DeckThumbnail
        deck={create(DeckThumbnailSchema, {
          deckId: "d1",
          title: "Replication basics",
          facts: ["6 cards", "4 min"],
          cover: { tone: 3 },
          action: openScreen("deck", { deck_id: "d1" }),
        })}
      />,
    );
    const link = screen.getByRole("link", { name: "Replication basics, 6 cards, 4 min" });
    expect(link.getAttribute("href")).toBe("/decks/d1");
    expect(link.textContent).toContain("4 min");
  });

  it("an unknown action leaves the thumbnail without a link", () => {
    render(<DeckThumbnail deck={create(DeckThumbnailSchema, { deckId: "d1", title: "T", action: openScreen("settings") })} />);
    expect(screen.queryByRole("link")).toBeNull();
  });
});

it("cover tones wrap, so any server value is safe", () => {
  expect(toneClass(3)).toBe("bg-tone-3");
  expect(toneClass(11)).toBe("bg-tone-3");
  expect(toneClass(-1)).toBe("bg-tone-7");
});

describe("FinishWidget", () => {
  it("keeps answers hidden until asked, and offers next actions", () => {
    const { container } = render(
      <FinishWidget
        widget={create(FinishWidgetSchema, {
          title: "You finished Replication basics",
          checks: [{ id: "k1", prompt: "Why replicate?", answer: "Availability" }],
          actions: [{ label: "Back to home", action: openScreen("home") }],
        })}
      />,
    );
    expect(container.querySelector("details")?.open).toBe(false);
    expect(container.querySelector("details")?.textContent).toContain("Availability");
    expect(screen.getByRole("link", { name: "Back to home" }).getAttribute("href")).toBe("/");
  });
});

describe("GeneratedCover", () => {
  it("shows the deck's image behind its title when it has one", () => {
    const { container } = render(
      <DeckThumbnail deck={create(DeckThumbnailSchema, { deckId: "d1", title: "Replication", cover: { tone: 1, imageUrl: "https://media/c.png" } })} />,
    );
    expect(container.querySelector("img")?.getAttribute("src")).toBe("https://media/c.png");
    expect(container.textContent).toContain("Replication");
  });
  it("draws a generated cover without an image", () => {
    const { container } = render(<DeckThumbnail deck={create(DeckThumbnailSchema, { deckId: "d1", title: "Replication" })} />);
    expect(container.querySelector("img")).toBeNull();
  });
});
