import { describe, expect, it } from "vitest";
import { verticalFlow } from "./diagram";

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
