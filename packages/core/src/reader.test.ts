import { describe, expect, it } from "vitest";
import { clipAtOrAfter, listenLeftMs, listenTime, nextClip } from "./reader";

describe("listening", () => {
  const clips = [40_000, 0, 30_000, 20_000];

  it("plays clips in card order, passing over cards without one", () => {
    expect(nextClip(clips, 0)).toBe(2);
    expect(nextClip(clips, 2)).toBe(3);
    expect(nextClip(clips, 3)).toBe(-1);
    expect(clipAtOrAfter(clips, 1)).toBe(2);
    expect(clipAtOrAfter(clips, 0)).toBe(0);
    expect(clipAtOrAfter([0, 0], 0)).toBe(-1);
  });

  it("counts the time left from a point in a clip", () => {
    expect(listenLeftMs(clips, 0)).toBe(90_000);
    expect(listenLeftMs(clips, 2, 10_000)).toBe(40_000);
    expect(listenLeftMs(clips, 3, 99_000)).toBe(0);
  });

  it("rounds for a glance", () => {
    expect(listenTime(44_600)).toBe("45 sec");
    expect(listenTime(370_000)).toBe("6 min");
  });
});
