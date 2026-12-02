"use client";

import type { DiagramContent } from "@rel/contracts/knowledge/v1/knowledge_pb";
import { useEffect, useId, useMemo, useState } from "react";
import { parseTimeline, type TimelineEntry, verticalFlow } from "./diagram";

let mermaidReady: Promise<typeof import("mermaid").default> | null = null;

/** Loads Mermaid once, only when a card has a diagram. */
function loadMermaid() {
  mermaidReady ??= import("mermaid").then(({ default: mermaid }) => {
    const dark = window.matchMedia?.("(prefers-color-scheme: dark)").matches ?? false;
    mermaid.initialize({
      startOnLoad: false,
      securityLevel: "strict",
      theme: dark ? "dark" : "neutral",
      fontFamily: "inherit",
      // Chart bars and lines in the app's signal blue (globals.css), not grey.
      themeVariables: { xyChart: { plotColorPalette: dark ? "#8ea6ff" : "#2b4fc7" } },
      // Fit the card's width: flows are vertical (see verticalFlow), so they
      // stay readable without sideways scrolling.
      flowchart: { useMaxWidth: true },
      sequence: { useMaxWidth: true },
    });
    return mermaid;
  });
  return mermaidReady;
}

export function DiagramItem({ diagram }: { diagram: DiagramContent }) {
  const timeline = useMemo(() => parseTimeline(diagram.source), [diagram.source]);
  if (timeline) return <Timeline entries={timeline} alt={diagram.alt} caption={diagram.caption} />;
  return <MermaidDiagram diagram={diagram} />;
}

/**
 * A timeline drawn top to bottom by the app: a rail with one dot per period.
 * Real text, so it stays readable on a phone and to screen readers.
 */
function Timeline({ entries, alt, caption }: { entries: TimelineEntry[]; alt: string; caption: string }) {
  return (
    <figure className="my-1">
      {/* Date and event on one line, so a timeline stays compact on a phone. */}
      <ol aria-label={alt} className="relative ml-1.5 border-l-2 border-line">
        {entries.map((e, i) => (
          <li key={i} className="relative flex gap-3 pb-2.5 pl-4 last:pb-0">
            <span aria-hidden="true" className="absolute top-[0.5rem] -left-[0.4rem] size-3 rounded-full bg-signal" />
            <span className="w-[4.2rem] shrink-0 font-semibold tabular-nums">{e.period}</span>
            <span className="min-w-0 text-[0.95rem] leading-snug">
              {e.events.map((ev, j) => (
                <span key={j} className="block">
                  {ev}
                </span>
              ))}
            </span>
          </li>
        ))}
      </ol>
      {caption && <figcaption className="mt-3 text-[0.9rem] text-muted">{caption}</figcaption>}
    </figure>
  );
}

function MermaidDiagram({ diagram }: { diagram: DiagramContent }) {
  const id = "d" + useId().replace(/[^a-zA-Z0-9]/g, "");
  const [svg, setSvg] = useState<string | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let cancelled = false;
    loadMermaid()
      .then((m) => m.render(id, verticalFlow(diagram.source)))
      .then(({ svg }) => !cancelled && setSvg(svg))
      .catch(() => !cancelled && setFailed(true));
    return () => {
      cancelled = true;
    };
  }, [id, diagram.source]);

  return (
    <figure className="my-1">
      {svg ? (
        // Rendered by Mermaid in strict mode (sanitised SVG, no scripts).
        <div
          role="img"
          aria-label={diagram.alt}
          className="flex justify-center [&_svg]:h-auto [&_svg]:max-h-[40vh] [&_svg]:max-w-full"
          dangerouslySetInnerHTML={{ __html: svg }}
        />
      ) : (
        <div className="rounded-lg border border-dashed border-line p-4 text-[0.95rem] text-muted">
          {failed ? diagram.alt || "This diagram could not be drawn." : "Drawing diagram…"}
        </div>
      )}
      {diagram.caption && <figcaption className="mt-2 text-center text-[0.9rem] text-muted">{diagram.caption}</figcaption>}
    </figure>
  );
}
