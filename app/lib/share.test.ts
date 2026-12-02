import { create } from "@bufbuild/protobuf";
import { ReaderCardSchema } from "@rel/contracts/gateway/v1/screens_pb";
import { expect, it } from "vitest";
import { cardShareText } from "./share";

it("shares the card's content, where it is from, and the question", () => {
  const card = create(ReaderCardSchema, {
    cardId: "c1",
    version: 2,
    mediaItems: [
      { id: "t1", content: { case: "text", value: { markdown: "## Why keys?\n\nReact matches **items** by key." } } },
      { id: "d1", content: { case: "diagram", value: { source: "graph TD; A-->B", alt: "A list re-rendering", caption: "Figure 1" } } },
      { id: "i1", content: { case: "image", value: { assetId: "a1", alt: "Two lists" } } },
    ],
  });
  const text = cardShareText({
    intro: "I'm learning with REL.", card, deckTitle: "React", position: 3, total: 7,
    link: "https://rel.example/decks/d1?card=3", question: "  Why not use the index?  ",
  });
  expect(text).toBe(
    [
      "I'm learning with REL.",
      "",
      "---",
      "## Why keys?\n\nReact matches **items** by key.\n\n[Diagram: A list re-rendering] Figure 1\n\n[Image: Two lists]",
      "---",
      "",
      'From "React", card 3 of 7: https://rel.example/decks/d1?card=3',
      "",
      "My question: Why not use the index?",
    ].join("\n"),
  );
});
