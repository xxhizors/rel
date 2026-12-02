/**
 * Flowcharts are drawn top to bottom: on a phone a vertical flow fits the
 * screen and reads naturally while scrolling, where a left-to-right one has
 * to shrink or scroll sideways. Authors are asked to write `graph TD` (relify
 * spec); this turns any left-to-right flowchart vertical as well.
 */
export function verticalFlow(source: string): string {
  return source.replace(/^(\s*(?:graph|flowchart)\s+)(LR|RL)\b/m, (_, head: string, dir: string) => head + (dir === "LR" ? "TD" : "BT"));
}

/** One period of a timeline and what happened in it. */
export type TimelineEntry = { period: string; events: string[] };

/**
 * Reads a Mermaid `timeline` ("1859 : Riemann states it : another event") so
 * the app can draw it top to bottom: Mermaid draws timelines left to right,
 * which on a phone shrinks the text past reading. Returns null for any other
 * diagram. A `title` line is skipped (the card's heading names the timeline);
 * `section` lines are kept as periods without events.
 */
export function parseTimeline(source: string): TimelineEntry[] | null {
  const lines = source.split("\n").map((l) => l.trim()).filter(Boolean);
  if (lines[0] !== "timeline") return null;
  const entries: TimelineEntry[] = [];
  for (const line of lines.slice(1)) {
    if (line.startsWith("title ")) continue;
    if (line.startsWith("section ")) {
      entries.push({ period: line.slice("section ".length), events: [] });
      continue;
    }
    const [head, ...rest] = line.split(" : ").map((p) => p.trim());
    if (line.startsWith(": ") && entries.length > 0) {
      // A continuation line adds events to the period above it.
      entries[entries.length - 1]!.events.push(...line.slice(2).split(" : ").map((p) => p.trim()));
      continue;
    }
    entries.push({ period: head ?? "", events: rest.filter(Boolean) });
  }
  return entries;
}
