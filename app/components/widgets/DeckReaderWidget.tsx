"use client";

import { cardIndexFromParam, cardParam, resolveAction } from "@rel/core";
import type { DeckReaderWidget as Reader, ReaderCard } from "@rel/contracts/gateway/v1/screens_pb";
import { useRouter, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { MediaItemView } from "../media/MediaItemView";
import { ActionLink } from "../screen/ActionLink";
import { AppHeader } from "../ui/AppHeader";
import { AskPanel } from "./AskPanel";
import { DeckOutline } from "./DeckOutline";
import { ListenBar } from "./ListenBar";
import { CardClock, sendProgress } from "@/lib/progress";

const SWIPE_PX = 60;
/** A press that moves further than this is a drag (selecting text), not a tap. */
const DRAG_PX = 8;
/** The left part of the screen goes back; the rest goes forward. */
const BACK_ZONE = 0.35;
/** Taps on these never turn the page. */
const INTERACTIVE = "a, button, input, textarea, select, summary, details, label, video, audio, iframe, [role='button']";

/**
 * Reads a deck one card per screen; a card is written to about fill a phone
 * screen (relify spec), and its visuals are height-capped so it rarely
 * scrolls. Tapping the right of the screen
 * goes forward, the left goes back; swipes and arrow keys work too. The
 * position lives in the URL (?card=3) so reloads and shared links land
 * on the same screen; without one, the deck opens where the reader left off.
 * Every card shown is reported as the reader's progress (lib/progress.ts).
 */
export function DeckReaderWidget({ widget }: { widget: Reader }) {
  const router = useRouter();
  const params = useSearchParams();
  const count = widget.cards.length;
  const index = params.has("card") ? cardIndexFromParam(params.get("card"), count) : Math.min(widget.startIndex, Math.max(count - 1, 0));
  const card = widget.cards[index];
  const finish = resolveAction(widget.finish);
  // Going back from the first card leaves the deck, the way close does: to
  // the card further reading came from, the track, or home.
  const leave = resolveAction(widget.close);
  const atEnd = index === count - 1;
  // While a question is being written, taps and keys don't turn the page.
  const [composing, setComposing] = useState(false);
  // The list of the deck's cards, opened from the position or progress bar.
  const [outlineOpen, setOutlineOpen] = useState(false);

  // The card on screen, updated as soon as the page turns: a key pressed right
  // after a tap can arrive before React re-renders with the new card.
  const pos = useRef(index);
  useLayoutEffect(() => {
    pos.current = index;
  }, [index]);

  // Progress: which card is on screen, and for how long it was read.
  const clock = useRef<CardClock | null>(null);
  const progress = useCallback(
    (cardId: string, finish = false) => {
      clock.current ??= new CardClock();
      void sendProgress({
        deckId: widget.deckId,
        deckVersion: widget.version,
        cardIds: widget.cards.map((c) => c.cardId),
        cardId,
        secondsOnCard: clock.current.lap(),
        finish,
      });
    },
    [widget],
  );
  // Opening the deck is the first report; every turn after it reports itself
  // (in turnTo), so quick turns that React shows as one render still count
  // each card passed.
  const opened = useRef(false);
  useEffect(() => {
    if (opened.current || !card) return;
    opened.current = true;
    progress(card.cardId);
  }, [card, progress]);
  useEffect(() => {
    const onVisibility = () => (document.hidden ? clock.current?.hidden() : clock.current?.visible());
    document.addEventListener("visibilitychange", onVisibility);
    return () => document.removeEventListener("visibilitychange", onVisibility);
  }, []);

  const turnTo = useCallback(
    (to: number) => {
      if (to < 0) {
        if (leave.kind === "path") router.push(leave.path);
        return;
      }
      if (to >= count) {
        const last = widget.cards[count - 1];
        if (last) progress(last.cardId, true);
        if (finish.kind === "path") router.push(finish.path);
        return;
      }
      const next = widget.cards[to];
      if (next && to !== pos.current) progress(next.cardId);
      const url = new URL(window.location.href);
      url.searchParams.set("card", cardParam(to));
      window.history.replaceState(null, "", url);
      pos.current = to;
      window.scrollTo({ top: 0 });
    },
    [count, finish, leave, router, progress, widget.cards],
  );
  const go = useCallback((by: 1 | -1) => turnTo(pos.current + by), [turnTo]);
  const listenable = widget.cards.some((c) => c.audioAssetId);

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (composing || outlineOpen || e.altKey || e.metaKey || e.ctrlKey) return;
      // Media controls and fields use the arrow keys themselves.
      if (e.target instanceof Element && e.target.closest("input, textarea, video, audio, iframe")) return;
      if (e.key === "ArrowRight") go(1);
      if (e.key === "ArrowLeft") go(-1);
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [go, composing, outlineOpen]);

  const start = useRef<{ x: number; y: number } | null>(null);
  const swiped = useRef(false);

  if (!card) {
    return <p className="mt-16 text-center text-muted">This deck has no cards.</p>;
  }

  function onTap(e: React.MouseEvent) {
    if (swiped.current) {
      swiped.current = false;
      return;
    }
    if (composing) return;
    if (e.target instanceof Element && e.target.closest(INTERACTIVE)) return;
    // A press that moved was a drag to select text, not a tap.
    const s = start.current;
    if (s && Math.hypot(e.clientX - s.x, e.clientY - s.y) > DRAG_PX) return;
    go(e.clientX < window.innerWidth * BACK_ZONE ? -1 : 1);
  }

  return (
    <div className="flex min-h-dvh flex-col">
      <AppHeader
        end={
          <button
            type="button"
            onClick={() => setOutlineOpen(true)}
            aria-haspopup="dialog"
            aria-label={`Card ${index + 1} of ${count}. Show all cards`}
            className="inline-flex min-h-11 items-center gap-1.5 rounded-md px-1.5 text-[0.9rem] text-muted tabular-nums hover:text-ink"
          >
            <span aria-live="polite">
              {index + 1} of {count}
            </span>
            <ListIcon />
          </button>
        }
        below={<Progress index={index} cards={widget.cards} onOpen={() => setOutlineOpen(true)} />}
      >
        <div className="border-l border-line pl-3">
          {/* Opened from another deck's further reading: the way back to that card. */}
          {widget.back && (
            <ActionLink
              action={widget.back.action}
              label={`Back to ${widget.back.label}`}
              className="flex max-w-full items-center gap-1 text-[0.8rem] leading-tight text-signal hover:underline"
            >
              <span aria-hidden="true">‹</span>
              <span className="truncate">{widget.back.label}</span>
            </ActionLink>
          )}
          {/* Up to where the deck was opened from: its track, the deck it came from, or home. */}
          <ActionLink action={widget.close} label="Close deck" className="block truncate font-serif text-[1rem] font-semibold hover:text-signal">
            <span aria-hidden="true">{widget.title}</span>
          </ActionLink>
        </div>
        <h1 className="sr-only">{widget.title}</h1>
      </AppHeader>
      {outlineOpen && (
        <DeckOutline
          title={widget.title}
          cards={widget.cards}
          index={index}
          estimatedMinutes={widget.estimatedMinutes}
          onPick={(i) => {
            setOutlineOpen(false);
            turnTo(i);
          }}
          onClose={() => setOutlineOpen(false)}
        />
      )}

      <main
        className={`relative flex-1 cursor-pointer touch-pan-y select-text px-4 pt-4 ${listenable ? "pb-24" : "pb-10"}`}
        onClick={onTap}
        // Quick taps are page turns, not double-clicks that select a word.
        onMouseDown={(e) => e.detail > 1 && !(e.target instanceof Element && e.target.closest(INTERACTIVE)) && e.preventDefault()}
        onPointerDown={(e) => (start.current = { x: e.clientX, y: e.clientY })}
        onPointerUp={(e) => {
          const s = start.current;
          if (!s || e.pointerType === "mouse" || composing) return;
          const dx = e.clientX - s.x;
          if (Math.abs(dx) > SWIPE_PX && Math.abs(dx) > Math.abs(e.clientY - s.y) * 1.5) {
            swiped.current = true;
            go(dx < 0 ? 1 : -1);
          }
        }}
      >
        <article key={`${card.cardId}:${index}`} className="mx-auto max-w-[38rem] cursor-auto">
          <div className="animate-[card-in_200ms_ease-out] space-y-5">
            {card.mediaItems.map((m) => (
              <MediaItemView key={m.id} item={m} assetUrls={widget.assetUrls} />
            ))}
          </div>
          {index === 0 && (
            <p className="mt-6 text-[0.85rem] text-muted">Tap the right side for next, the left to go back.</p>
          )}
          <CardFooter card={card}>
            {widget.ask && (
              <AskPanel
                config={widget.ask}
                card={card}
                deckId={widget.deckId}
                deckTitle={widget.title}
                trackId={params.get("track") ?? ""}
                position={index + 1}
                total={count}
                onComposingChange={setComposing}
              />
            )}
          </CardFooter>
        </article>

        <EdgeButton side="left" label="Back" disabled={composing} onClick={() => go(-1)} />
        {atEnd ? (
          <ActionLink
            action={widget.finish}
            label="Finish deck"
            className="fixed top-1/2 right-1 -translate-y-1/2 sr-only focus:not-sr-only focus:inline-flex focus:size-11 focus:items-center focus:justify-center focus:rounded-full focus:bg-sheet"
          >
            <span aria-hidden="true">›</span>
          </ActionLink>
        ) : (
          <EdgeButton side="right" label="Next" disabled={composing} onClick={() => go(1)} />
        )}
      </main>
      <ListenBar
        deckId={widget.deckId}
        deckTitle={widget.title}
        cards={widget.cards}
        assetUrls={widget.assetUrls}
        index={index}
        onTurn={turnTo}
      />
    </div>
  );
}

/**
 * Page turning for screen readers and keyboards; nothing on screen. Everyone
 * else taps the sides of the screen, swipes, or uses the arrow keys.
 */
function EdgeButton({ side, label, disabled, onClick }: { side: "left" | "right"; label: string; disabled: boolean; onClick: () => void }) {
  return (
    <button
      type="button"
      aria-label={label}
      disabled={disabled}
      onClick={onClick}
      className={`fixed top-1/2 -translate-y-1/2 ${side === "left" ? "left-1" : "right-1"} sr-only focus:not-sr-only focus:inline-flex focus:size-11 focus:items-center focus:justify-center focus:rounded-full focus:bg-sheet`}
    >
      <span aria-hidden="true">{side === "left" ? "‹" : "›"}</span>
    </button>
  );
}

/**
 * One segment per card: the deck is a sequence, and you can see where you are
 * in it. A dot under a segment marks a card with further reading. Tapping the
 * bar shows the outline.
 */
function Progress({ index, cards, onOpen }: { index: number; cards: ReaderCard[]; onOpen: () => void }) {
  const count = cards.length;
  return (
    <button
      type="button"
      onClick={onOpen}
      aria-label="Show all cards"
      className="mx-auto block w-full max-w-[42rem] cursor-pointer px-4 pt-1 pb-1.5 sm:px-8"
    >
      <span
        role="progressbar"
        aria-label="Progress through the deck"
        aria-valuemin={1}
        aria-valuemax={count}
        aria-valuenow={index + 1}
        className="flex gap-1"
      >
        {cards.map((c, i) => (
          <span key={i} className="flex flex-1 flex-col items-center gap-[3px]">
            <span className="h-1 w-full overflow-hidden rounded-full bg-line">
              <span
                className="block h-full rounded-full bg-signal transition-[width] duration-300"
                style={{ width: i <= index ? "100%" : "0%" }}
              />
            </span>
            <span
              data-further={c.furtherReading.length > 0 || undefined}
              className={`size-1 rounded-full ${c.furtherReading.length > 0 ? (i <= index ? "bg-signal" : "bg-muted") : "bg-transparent"}`}
            />
          </span>
        ))}
      </span>
    </button>
  );
}

function ListIcon() {
  return (
    <svg viewBox="0 0 16 16" className="size-4" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" aria-hidden="true">
      <path d="M5.5 4h8M5.5 8h8M5.5 12h8" />
      <circle cx="2.5" cy="4" r="0.6" fill="currentColor" />
      <circle cx="2.5" cy="8" r="0.6" fill="currentColor" />
      <circle cx="2.5" cy="12" r="0.6" fill="currentColor" />
    </svg>
  );
}

/**
 * Sources (folded away), further reading, and Ask.
 * Quiet, so the idea on the screen stays the focus.
 */
function CardFooter({ card, children }: { card: ReaderCard; children?: React.ReactNode }) {
  return (
    <div className="mt-8 space-y-3 text-[0.9rem] text-muted">
      {card.furtherReading.length > 0 && (
        <nav aria-label="Further reading">
          <h3 className="text-[0.9rem] font-semibold text-ink">Further reading</h3>
          <ul className="mt-1 space-y-1">
            {card.furtherReading.map((link) => (
              <li key={link.label}>
                <ActionLink
                  action={link.action}
                  className="inline-flex min-h-11 items-center gap-2 font-serif text-[1.05rem] text-signal underline underline-offset-4"
                >
                  <span aria-hidden="true">›</span>
                  {link.label}
                </ActionLink>
              </li>
            ))}
          </ul>
        </nav>
      )}
      {card.citations.length > 0 && (
        <details className="group">
          <summary className="inline-flex min-h-11 cursor-pointer list-none items-center gap-1.5 hover:text-ink [&::-webkit-details-marker]:hidden">
            <span aria-hidden="true" className="transition-transform group-open:rotate-90">›</span>
            Sources ({card.citations.length})
          </summary>
          <div className="mt-1 space-y-1 leading-relaxed [overflow-wrap:anywhere]">
            {card.citations.map((c, i) => (
              <p key={i}>
                {c.sourceUrl ? (
                  <a href={c.sourceUrl} target="_blank" rel="noopener noreferrer" className="underline underline-offset-2">
                    {c.sourceTitle || c.sourceUrl}
                  </a>
                ) : (
                  c.sourceTitle || c.sourceId
                )}
                {c.locator && `, ${c.locator}`}
              </p>
            ))}
          </div>
        </details>
      )}
      {children}
    </div>
  );
}
