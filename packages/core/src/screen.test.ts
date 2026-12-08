import { create } from "@bufbuild/protobuf";
import { ActionSchema, ScreenSchema, WidgetSchema } from "@rel/contracts/gateway/v1/screens_pb";
import { describe, expect, it } from "vitest";
import { cardIndexFromParam, clientHeader, CATALOGUE_VERSION, drawableWidgets, progress, resolveAction } from "./index";

describe("drawableWidgets", () => {
  it("skips widget kinds the app does not know", () => {
    const screen = create(ScreenSchema, {
      widgets: [
        create(WidgetSchema, { id: "h", kind: { case: "header", value: { title: "REL" } } }),
        create(WidgetSchema, { id: "future" }), // a newer kind arrives with no known case
      ],
    });
    expect(drawableWidgets(screen).map((w) => w.id)).toEqual(["h"]);
  });
});

describe("resolveAction", () => {
  const open = (name: string, params: Record<string, string> = {}) =>
    create(ActionSchema, { kind: { case: "openScreen", value: { name, params } } });

  it.each([
    [open("home"), { kind: "path", path: "/" }],
    [open("deck", { deck_id: "d 1" }), { kind: "path", path: "/decks/d%201" }],
    [open("deck_finish", { deck_id: "d1" }), { kind: "path", path: "/decks/d1/finish" }],
    [open("track", { track_id: "t 1" }), { kind: "path", path: "/tracks/t%201" }],
    [open("track"), { kind: "none" }],
    [open("deck", { deck_id: "d1", track_id: "t1" }), { kind: "path", path: "/decks/d1?track=t1" }],
    [open("deck_finish", { deck_id: "d1", track_id: "t1" }), { kind: "path", path: "/decks/d1/finish?track=t1" }],
    [open("deck", { deck_id: "d2", from: "d1.4.t1" }), { kind: "path", path: "/decks/d2?from=d1.4.t1" }],
    [open("deck", { deck_id: "d1", track_id: "t1", card: "4", from: "d0.2" }), { kind: "path", path: "/decks/d1?track=t1&card=4&from=d0.2" }],
    [open("deck_finish", { deck_id: "d1", later: "d2" }), { kind: "path", path: "/decks/d1/finish?later=d2" }],
    [open("deck"), { kind: "none" }],
    [open("settings"), { kind: "none" }],
    [create(ActionSchema, { kind: { case: "openUrl", value: { url: "https://example.com" } } }), { kind: "external", url: "https://example.com" }],
    [create(ActionSchema, { kind: { case: "openUrl", value: { url: "javascript:alert(1)" } } }), { kind: "none" }],
    [undefined, { kind: "none" }],
  ])("%#", (action, want) => {
    expect(resolveAction(action)).toEqual(want);
  });
});

describe("reading position", () => {
  it.each([
    [null, 6, 0],
    ["1", 6, 0],
    ["3", 6, 2],
    ["99", 6, 5],
    ["0", 6, 0],
    ["abc", 6, 0],
    ["2", 0, 0],
  ])("card=%s of %i → index %i", (param, count, want) => {
    expect(cardIndexFromParam(param, count)).toBe(want);
  });
  it("progress counts the current card as read", () => {
    expect(progress(2, 6)).toBe(0.5);
    expect(progress(0, 0)).toBe(0);
  });
});

it("client header carries the catalogue version", () => {
  expect(clientHeader("web@0.1.0")).toBe(`catalogue=${CATALOGUE_VERSION}; app=web@0.1.0`);
});
