import { create } from "@bufbuild/protobuf";
import { ScreenSchema } from "@rel/contracts/gateway/v1/screens_pb";
import { describe, expect, it } from "vitest";
import { mediaSourceUrl, proxiedMediaPath, proxyScreenMedia } from "./media";

const SOURCE = "http://localhost:8333/rel-media/assets/";
const signed = "http://localhost:8333/rel-media/assets/a1?X-Amz-Signature=abc&X-Amz-Expires=3600";

describe("media links", () => {
  it("round-trips a signed storage URL through the viewer path", () => {
    const param = new URLSearchParams(proxiedMediaPath(signed).split("?")[1]).get("u");
    expect(mediaSourceUrl(param, SOURCE)).toBe(signed);
  });

  it.each([
    ["another host", "http://evil.example/rel-media/assets/a1"],
    ["another bucket", "http://localhost:8333/other/assets/a1"],
    ["outside the assets folder", "http://localhost:8333/rel-media/private/a1"],
    ["a path escaping the folder", "http://localhost:8333/rel-media/assets/../private/a1"],
  ])("refuses %s", (_, url) => {
    const param = Buffer.from(url).toString("base64url");
    expect(mediaSourceUrl(param, SOURCE)).toBeNull();
  });

  it("refuses missing or garbage parameters", () => {
    expect(mediaSourceUrl(null, SOURCE)).toBeNull();
    expect(mediaSourceUrl("%%%", SOURCE)).toBeNull();
  });

  it("rewrites covers and card media in a screen", () => {
    const screen = create(ScreenSchema, {
      widgets: [
        { id: "s", kind: { case: "shelf", value: { items: [
          { kind: { case: "deck", value: { deckId: "d1", cover: { imageUrl: signed } } } },
          { kind: { case: "deck", value: { deckId: "d2", cover: {} } } },
          { kind: { case: "track", value: { trackId: "t1", cover: { imageUrl: signed } } } },
        ] } } },
        { id: "r", kind: { case: "deckReader", value: { assetUrls: { a1: signed } } } },
      ],
    });
    proxyScreenMedia(screen);
    const shelf = screen.widgets[0]!.kind.value as { items: { kind: { value: { cover?: { imageUrl: string } } } }[] };
    expect(shelf.items[0]!.kind.value.cover!.imageUrl).toBe(proxiedMediaPath(signed));
    expect(shelf.items[1]!.kind.value.cover!.imageUrl).toBe("");
    expect(shelf.items[2]!.kind.value.cover!.imageUrl).toMatch(/^\/media\?u=/);
    const reader = screen.widgets[1]!.kind.value as { assetUrls: Record<string, string> };
    expect(reader.assetUrls.a1).toBe(proxiedMediaPath(signed));
  });
});
