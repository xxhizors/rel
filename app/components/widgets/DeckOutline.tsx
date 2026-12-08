"use client";

import type { ReaderCard } from "@rel/contracts/gateway/v1/screens_pb";
import { useEffect, useRef } from "react";
import { Check } from "./ReadMark";

type Props = {
  title: string;
  cards: ReaderCard[];
  /** The card on screen, 0-based. */
  index: number;
  estimatedMinutes: number;
  /** Go to a card, 0-based. */
  onPick: (index: number) => void;
  onClose: () => void;
};

/**
 * What is in the deck, the way a track lists its parts: every card by its
 * headline, the ones already passed, the one on screen, and which have
 * further reading. Tapping a card goes to it.
 */
export function DeckOutline({ title, cards, index, estimatedMinutes, onPick, onClose }: Props) {
  const closeRef = useRef<HTMLButtonElement>(null);
  const currentRef = useRef<HTMLButtonElement>(null);
  // The latest onClose, so the effect below runs once per opening.
  const close = useRef(onClose);
  useEffect(() => {
    close.current = onClose;
  });

  useEffect(() => {
    const before = document.activeElement as HTMLElement | null;
    closeRef.current?.focus();
    currentRef.current?.scrollIntoView?.({ block: "center" });
    function onKey(e: KeyboardEvent) {
      if (e.key === "Escape") close.current();
    }
    window.addEventListener("keydown", onKey);
    const { overflow } = document.body.style;
    document.body.style.overflow = "hidden";
    return () => {
      window.removeEventListener("keydown", onKey);
      document.body.style.overflow = overflow;
      before?.focus?.();
    };
  }, []);

  const facts = [`${cards.length} ${cards.length === 1 ? "card" : "cards"}`, estimatedMinutes > 0 ? `${estimatedMinutes} min` : ""].filter(Boolean);

  return (
    <div className="fixed inset-0 z-30 flex items-end justify-center sm:items-center">
      <button type="button" aria-label="Close" tabIndex={-1} onClick={onClose} className="absolute inset-0 cursor-default bg-ink/30" />
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="deck-outline-title"
        className="relative flex max-h-[85dvh] w-full max-w-[42rem] flex-col rounded-t-2xl bg-sheet shadow-xl sm:rounded-2xl"
      >
        <div className="flex items-start gap-3 border-b border-line px-5 pt-4 pb-3">
          <div className="min-w-0 flex-1">
            <h2 id="deck-outline-title" className="font-serif text-[1.15rem] leading-snug font-semibold">
              {title}
            </h2>
            <p className="mt-0.5 text-[0.9rem] text-muted">
              {facts.join(" · ")} · on card {index + 1}
            </p>
          </div>
          <button
            ref={closeRef}
            type="button"
            onClick={onClose}
            aria-label="Close the list of cards"
            className="-mr-2 inline-flex size-11 shrink-0 items-center justify-center rounded-full text-[1.3rem] text-muted hover:bg-paper hover:text-ink"
          >
            <span aria-hidden="true">×</span>
          </button>
        </div>

        <ol className="flex-1 divide-y divide-line overflow-y-auto overscroll-contain px-2 pb-[max(0.5rem,env(safe-area-inset-bottom))]">
          {cards.map((card, i) => {
            const here = i === index;
            const passed = i < index;
            const further = card.furtherReading.length;
            const name = card.headline || `Card ${i + 1}`;
            const state = here ? "You are here" : passed ? "Read" : "";
            return (
              <li key={`${card.cardId}:${i}`}>
                <button
                  ref={here ? currentRef : undefined}
                  type="button"
                  onClick={() => onPick(i)}
                  aria-current={here ? "step" : undefined}
                  aria-label={[`Card ${i + 1}`, name, state, further > 0 ? "has further reading" : ""].filter(Boolean).join(", ")}
                  className={`group flex min-h-14 w-full items-center gap-3 rounded-lg px-3 py-3 text-left hover:bg-paper ${here ? "bg-paper" : ""}`}
                >
                  <span
                    aria-hidden="true"
                    className={`w-7 shrink-0 text-right font-serif text-[1.15rem] leading-none font-semibold tabular-nums ${here ? "text-signal" : "text-muted"}`}
                  >
                    {i + 1}
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className={`block leading-snug ${passed ? "text-muted" : "text-ink"} ${here ? "font-semibold" : ""}`}>{name}</span>
                    {(here || further > 0) && (
                      <span className="mt-0.5 flex flex-wrap gap-x-3 text-[0.8rem] text-muted">
                        {here && <span className="font-medium text-signal">You are here</span>}
                        {further > 0 && (
                          <span className="inline-flex items-center gap-1">
                            <BranchIcon />
                            Further reading
                          </span>
                        )}
                      </span>
                    )}
                  </span>
                  {passed && (
                    <span aria-hidden="true" className="inline-flex size-5 shrink-0 items-center justify-center rounded-full bg-line text-muted">
                      <Check className="size-3.5" />
                    </span>
                  )}
                </button>
              </li>
            );
          })}
          <li className="px-3 py-3 text-[0.9rem] text-muted">
            <span className="ml-10 block">Then a few questions to test yourself.</span>
          </li>
        </ol>
      </div>
    </div>
  );
}

function BranchIcon() {
  return (
    <svg viewBox="0 0 16 16" className="size-3.5" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <circle cx="4" cy="3.5" r="1.5" />
      <circle cx="4" cy="12.5" r="1.5" />
      <circle cx="12" cy="6" r="1.5" />
      <path d="M4 5v6M12 7.5c0 2.5-3 2.5-6.5 4" />
    </svg>
  );
}
