/**
 * Flowcharts are drawn top to bottom: on a phone a vertical flow fits the
 * screen and reads naturally while scrolling, where a left-to-right one has
 * to shrink or scroll sideways. Authors are asked to write `graph TD` (relify
 * spec); this turns any left-to-right flowchart vertical as well.
 */
export function verticalFlow(source: string): string {
  return source.replace(/^(\s*(?:graph|flowchart)\s+)(LR|RL)\b/m, (_, head: string, dir: string) => head + (dir === "LR" ? "TD" : "BT"));
}
