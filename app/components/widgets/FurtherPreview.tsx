"use client";

import type { FurtherDeck } from "@rel/contracts/gateway/v1/screens_pb";
import { useEffect, useRef } from "react";
import { lockScroll } from "@/lib/scroll-lock";
import { buttonClass } from "../ui/Button";
import { GeneratedCover } from "./GeneratedCover";
import { CoverMark, readLabel } from "./ReadMark";

type Props = {
  further: FurtherDeck;
  /** Already chosen to read after this deck. */
  queued: boolean;
  /** Read now was pressed and the deck is loading. */
  opening: boolean;
  onRead: () => void;
  onLater: () => void;
  onClose: () => void;
};

/**
 * A look at a further-reading deck before leaving the card: what it is, how
 * long, and what it covers. Read it now, over this card and back to it, or
 * after this deck.
 */
export function FurtherPreview({ further, queued, opening, onRead, onLater, onClose }: Props) {
  const deck = further.deck;
  const readRef = useRef<HTMLButtonElement>(null);
  const close = useRef(onClose);
  useEffect(() => {
    close.current = onClose;
  });

  useEffect(() => {
    const before = document.activeElement as HTMLElement | null;
    readRef.current?.focus();
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") close.current();
    }
    window.addEventListener("keydown", onKey);
    const unlock = lockScroll();
    return () => {
      window.removeEventListener("keydown", onKey);
      unlock();
      before?.focus?.();
    };
  }, []);

  if (!deck) return null;
  const facts = [...readLabel(deck.readState), ...deck.facts];

  return (
    <div className="fixed inset-0 z-30 flex items-end justify-center sm:items-center">
      <button type="button" aria-label="Close" tabIndex={-1} onClick={onClose} className="absolute inset-0 cursor-default bg-ink/30" />
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="further-preview-title"
        className="relative flex max-h-[85dvh] w-full max-w-[42rem] flex-col overflow-y-auto rounded-t-2xl bg-sheet px-5 pt-5 pb-[max(1.25rem,env(safe-area-inset-bottom))] shadow-xl sm:rounded-2xl"
      >
        <button
          type="button"
          onClick={onClose}
          aria-label="Close the preview"
          className="absolute top-2 right-2 inline-flex size-11 items-center justify-center rounded-full text-[1.3rem] text-muted hover:bg-paper hover:text-ink"
        >
          <span aria-hidden="true">×</span>
        </button>

        <p className="text-[0.8rem] font-medium tracking-wide text-muted uppercase">Further reading</p>
        <div className="mt-3 flex gap-4">
          <div className="w-24 shrink-0">
            <GeneratedCover cover={deck.cover} title={deck.title}>
              <CoverMark state={deck.readState} />
            </GeneratedCover>
          </div>
          <div className="min-w-0 flex-1 pr-8">
            <h2 id="further-preview-title" className="font-serif text-[1.25rem] leading-snug font-semibold text-balance">
              {deck.title}
            </h2>
            {facts.length > 0 && (
              <p className="mt-1 flex flex-wrap gap-x-3 text-[0.9rem] text-muted">
                {facts.map((f, i) => (
                  <span key={f} className={i === 0 && deck.readState?.label ? "font-medium text-ink" : ""}>
                    {f}
                  </span>
                ))}
              </p>
            )}
          </div>
        </div>

        {further.headlines.length > 0 && (
          <>
            <h3 className="mt-5 text-[0.9rem] font-semibold">What it covers</h3>
            <ol className="mt-1.5 space-y-1.5">
              {further.headlines.map((h, i) => (
                <li key={i} className="flex gap-3 leading-snug">
                  <span aria-hidden="true" className="w-4 shrink-0 text-right font-serif text-muted tabular-nums">
                    {i + 1}
                  </span>
                  <span>{h}</span>
                </li>
              ))}
            </ol>
          </>
        )}

        <div className="mt-6 flex flex-wrap gap-3">
          <button ref={readRef} type="button" onClick={onRead} disabled={opening} className={buttonClass("primary", "compact")}>
            {opening ? "Opening…" : "Read now"}
          </button>
          <button type="button" onClick={onLater} disabled={queued} className={buttonClass("quiet", "compact")}>
            {queued ? "Added for after this deck" : "Read after this deck"}
          </button>
        </div>
        <p className="mt-3 text-[0.85rem] text-muted">
          {queued ? "It will be offered when you finish this deck." : "Read now opens it over this card; you come back here when you're done."}
        </p>
      </div>
    </div>
  );
}
