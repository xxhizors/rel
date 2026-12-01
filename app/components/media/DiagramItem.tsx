"use client";

import type { DiagramContent } from "@rel/contracts/knowledge/v1/knowledge_pb";
import { useEffect, useId, useState } from "react";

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
      // Keep diagrams at their natural size; wide ones scroll sideways on a
      // phone instead of shrinking until the labels are unreadable.
      flowchart: { useMaxWidth: false },
      sequence: { useMaxWidth: false },
    });
    return mermaid;
  });
  return mermaidReady;
}

export function DiagramItem({ diagram }: { diagram: DiagramContent }) {
  const id = "d" + useId().replace(/[^a-zA-Z0-9]/g, "");
  const [svg, setSvg] = useState<string | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let cancelled = false;
    loadMermaid()
      .then((m) => m.render(id, diagram.source))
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
          className="-mx-5 overflow-x-auto px-5 sm:mx-0 sm:px-0 [&_svg]:mx-auto [&_svg]:h-auto"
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
