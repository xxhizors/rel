"use client";

import type { AskConfig, ReaderCard } from "@rel/contracts/gateway/v1/screens_pb";
import { useEffect, useId, useState } from "react";
import { cardShareText } from "@/lib/share";
import { buttonClass } from "../ui/Button";

type Props = {
  config: AskConfig;
  card: ReaderCard;
  deckId: string;
  deckTitle: string;
  trackId: string;
  position: number;
  total: number;
  /**
   * Called with true while the reader is writing a question. The reader
   * hides its fixed bottom bar meanwhile: on phones the keyboard pushes fixed
   * bars up over the question box.
   */
  onComposingChange?: (composing: boolean) => void;
};

type Outcome = "shared" | "copied" | "failed" | null;

/**
 * Ask about a card: the reader writes what is unclear; the question is saved
 * (so the deck can be improved where readers get stuck) and the card's text
 * plus the question goes to the reader's own AI app through the share sheet,
 * or to the clipboard where sharing is not available.
 */
export function AskPanel({ config, card, deckId, deckTitle, trackId, position, total, onComposingChange }: Props) {
  const [open, setOpen] = useState(false);
  const [question, setQuestion] = useState("");
  const [outcome, setOutcome] = useState<Outcome>(null);
  const composing = open && outcome === null;
  useEffect(() => {
    onComposingChange?.(composing);
  }, [composing, onComposingChange]);
  // Leaving the card (unmount) always gives the bar back.
  useEffect(() => () => onComposingChange?.(false), [onComposingChange]);
  const fieldId = useId();
  const max = config.maxLength || 500;
  const text = question.trim();

  function record() {
    // Saved in the background: a hiccup here never blocks the reader.
    void fetch("/api/questions", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ cardId: card.cardId, cardVersion: card.version, deckId, trackId, question: text }),
    }).catch(() => {});
  }

  async function ask() {
    if (!text) return;
    record();
    const shareText = cardShareText({
      intro: config.shareIntro, card, deckTitle, position, total, link: window.location.href, question: text,
    });
    // The share sheet must open within the tap, so nothing is awaited before it.
    if (typeof navigator.share === "function") {
      try {
        await navigator.share({ text: shareText });
        setOutcome("shared");
      } catch (err) {
        // Closing the share sheet is not an error; the question is saved anyway.
        setOutcome(err instanceof DOMException && err.name === "AbortError" ? "shared" : await copy(shareText));
      }
      return;
    }
    setOutcome(await copy(shareText));
  }

  if (!open) {
    return (
      <button
        type="button"
        onClick={() => setOpen(true)}
        className="mt-6 inline-flex min-h-11 items-center gap-2 text-[0.95rem] font-semibold text-signal"
      >
        <span aria-hidden="true" className="flex size-6 items-center justify-center rounded-full border-2 border-current text-[0.8rem]">
          ?
        </span>
        {config.label}
      </button>
    );
  }

  return (
    <section aria-label={config.label} className="mt-6 rounded-xl border border-line bg-paper p-4">
      {outcome ? (
        <div role="status">
          <p className="text-[0.95rem]">
            {outcome === "copied" && "Copied. Paste it into your AI app. "}
            {outcome === "failed" && "Could not open your apps; copy the card text yourself. "}
            {config.thanks}
          </p>
          <button
            type="button"
            className="mt-3 min-h-11 text-[0.95rem] font-semibold text-signal"
            onClick={() => {
              setQuestion("");
              setOutcome(null);
            }}
          >
            Ask another question
          </button>
        </div>
      ) : (
        <>
          <label htmlFor={fieldId} className="block text-[0.95rem] font-semibold">
            {config.label}
          </label>
          <textarea
            id={fieldId}
            value={question}
            maxLength={max}
            rows={3}
            autoFocus
            placeholder={config.placeholder}
            onChange={(e) => setQuestion(e.target.value)}
            className="mt-2 w-full resize-y rounded-lg border border-line bg-sheet p-3 font-sans text-[1rem] leading-snug"
          />
          <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
            <span className="text-[0.85rem] text-muted tabular-nums" aria-live="polite">
              {question.length}/{max}
            </span>
            <div className="flex gap-2">
              <button type="button" onClick={() => setOpen(false)} className={buttonClass("quiet", "compact")}>
                Cancel
              </button>
              <button type="button" onClick={ask} disabled={!text} className={buttonClass("primary", "compact")}>
                {config.shareLabel}
              </button>
            </div>
          </div>
        </>
      )}
    </section>
  );
}

async function copy(text: string): Promise<Outcome> {
  try {
    await navigator.clipboard.writeText(text);
    return "copied";
  } catch {
    return "failed";
  }
}
