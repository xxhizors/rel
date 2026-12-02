import { describe, expect, it } from "vitest";
import { parseTimeline, verticalFlow } from "./diagram";

describe("verticalFlow", () => {
  it.each([
    ["graph LR\n  A --> B", "graph TD\n  A --> B"],
    ["flowchart LR\n  A --> B", "flowchart TD\n  A --> B"],
    ["graph RL\n  A --> B", "graph BT\n  A --> B"],
    ["  graph LR;\n  A-->B", "  graph TD;\n  A-->B"],
    ["graph TD\n  A --> B", "graph TD\n  A --> B"],
    ["sequenceDiagram\n  A->>B: LR", "sequenceDiagram\n  A->>B: LR"],
  ])("%j", (source, want) => {
    expect(verticalFlow(source)).toBe(want);
  });
});

describe("parseTimeline", () => {
  it("reads periods and their events, skipping the title", () => {
    expect(parseTimeline("timeline\n  title History\n  1737 : Euler links zeta to primes\n  6 Oct : Starts : OpenAI result\n")).toEqual([
      { period: "1737", events: ["Euler links zeta to primes"] },
      { period: "6 Oct", events: ["Starts", "OpenAI result"] },
    ]);
  });
  it("adds continuation lines to the period above", () => {
    expect(parseTimeline("timeline\n2026 : One\n     : Two")).toEqual([{ period: "2026", events: ["One", "Two"] }]);
  });
  it("is null for other diagrams", () => {
    expect(parseTimeline("graph TD\n A --> B")).toBeNull();
  });
});
