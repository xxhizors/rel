"use client";

import { cardIndexFromParam, cardParam, resolveAction } from "@rel/core";
import type { DeckReaderWidget as Reader, ReaderCard } from "@rel/contracts/gateway/v1/screens_pb";
import { useRouter, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import { MediaItemView } from "../media/MediaItemView";
import { ActionLink } from "../screen/ActionLink";
import { buttonClass } from "../ui/Button";
import { AskPanel } from "./AskPanel";

const SWIPE_PX = 60;

/**
 * Reads a deck card by card. The position lives in the URL (?card=3) so
 * reloads and shared links land on the same card.
 */
export function DeckReaderWidget({ widget }: { widget: Reader }) {
  const router = useRouter();
  const params = useSearchParams();
  const count = widget.cards.length;
  const index = cardIndexFromParam(params.get("card"), count);
  const card = widget.cards[index];
  const last = index === count - 1;
  const finish = resolveAction(widget.finish);

  const go = useCallback(
    (to: number) => {
      if (to < 0) return;
      if (to >= count) {
        if (finish.kind === "path") router.push(finish.path);
        return;
      }
      const url = new URL(window.location.href);
      url.searchParams.set("card", cardParam(to));
      window.history.replaceState(null, "", url);
      window.scrollTo({ top: 0 });
    },
    [count, finish, router],
  );

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.altKey || e.metaKey || e.ctrlKey) return;
      // Media controls and fields use the arrow keys themselves.
      if (e.target instanceof Element && e.target.closest("input, textarea, video, audio, iframe")) return;
      if (e.key === "ArrowRight") go(index + 1);
      if (e.key === "ArrowLeft") go(index - 1);
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [go, index]);

  const start = useRef<{ x: number; y: number } | null>(null);
  // While a question is being written the bottom bar is hidden (see AskPanel).
  const [composing, setComposing] = useState(false);

  if (!card) {
    return <p className="mt-16 text-center text-muted">This deck has no cards.</p>;
  }

  return (
    <div className="flex min-h-dvh flex-col">
      <header className="sticky top-0 z-10 bg-paper/90 backdrop-blur supports-[backdrop-filter]:bg-paper/75">
        <div className="mx-auto flex max-w-[42rem] items-center gap-3 px-4 pt-3 pb-2.5">
          <ActionLink
            action={widget.close}
            label="Close deck"
            className="-ml-2 inline-flex size-11 shrink-0 items-center justify-center rounded-full text-[1.4rem] text-muted hover:text-ink"
          >
            <span aria-hidden="true">×</span>
          </ActionLink>
          <h1 className="min-w-0 flex-1 truncate font-serif text-[1.05rem] font-semibold">{widget.title}</h1>
          <p className="shrink-0 text-[0.95rem] text-muted tabular-nums" aria-live="polite">
            {index + 1} of {count}
          </p>
        </div>
        <Progress index={index} count={count} />
      </header>

      <main
        className="flex-1 touch-pan-y px-4 pt-5 pb-32"
        onPointerDown={(e) => (start.current = { x: e.clientX, y: e.clientY })}
        onPointerUp={(e) => {
          const s = start.current;
          start.current = null;
          if (!s || e.pointerType === "mouse") return;
          const dx = e.clientX - s.x;
          if (Math.abs(dx) > SWIPE_PX && Math.abs(dx) > Math.abs(e.clientY - s.y) * 1.5) go(dx < 0 ? index + 1 : index - 1);
        }}
      >
        <CardView key={card.cardId + ":" + index} card={card} assetUrls={widget.assetUrls}>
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
        </CardView>
      </main>

      <nav
        hidden={composing}
        aria-label="Cards"
        className="fixed inset-x-0 bottom-0 border-t border-line bg-paper/95 backdrop-blur pb-[env(safe-area-inset-bottom)]"
      >
        <div className="mx-auto flex max-w-[42rem] items-center justify-between gap-3 px-4 py-3">
          <button type="button" onClick={() => go(index - 1)} disabled={index === 0} className={`shrink-0 ${buttonClass("quiet", "compact")}`}>
            Back
          </button>
          {/* The main action takes the room that is left on narrow phones. */}
          {last ? (
            <ActionLink action={widget.finish} className={`min-w-0 flex-1 sm:flex-none ${buttonClass("primary", "compact")}`}>
              Finish deck
            </ActionLink>
          ) : (
            <button type="button" onClick={() => go(index + 1)} className={`min-w-0 flex-1 sm:flex-none ${buttonClass("primary", "compact")}`}>
              Next card
            </button>
          )}
        </div>
      </nav>
    </div>
  );
}

/** One segment per card: the deck is a sequence, and you can see where you are in it. */
function Progress({ index, count }: { index: number; count: number }) {
  return (
    <div
      role="progressbar"
      aria-label="Progress through the deck"
      aria-valuemin={1}
      aria-valuemax={count}
      aria-valuenow={index + 1}
      className="mx-auto flex max-w-[42rem] gap-1 px-4 pb-2"
    >
      {Array.from({ length: count }, (_, i) => (
        <span
          key={i}
          className={`h-1 flex-1 rounded-full transition-colors duration-300 ${i <= index ? "bg-signal" : "bg-line"}`}
        />
      ))}
    </div>
  );
}

function CardView({ card, assetUrls, children }: { card: ReaderCard; assetUrls: Record<string, string>; children?: React.ReactNode }) {
  return (
    <article className="animate-[card-in_220ms_ease-out] mx-auto max-w-[38rem] rounded-2xl border border-line bg-sheet px-5 py-7 shadow-[0_1px_0_var(--color-line),0_12px_32px_-24px_rgb(30_42_38/0.35)] sm:px-9 sm:py-10">
      <div className="space-y-6">
        {card.mediaItems.map((m) => (
          <MediaItemView key={m.id} item={m} assetUrls={assetUrls} />
        ))}
      </div>
      {card.citations.length > 0 && (
        <footer className="mt-8 border-t border-line pt-4 text-[0.88rem] leading-relaxed text-muted [overflow-wrap:anywhere]">
          {card.citations.map((c, i) => (
            <p key={i}>
              Source:{" "}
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
        </footer>
      )}
      {card.furtherReading.length > 0 && (
        <nav aria-label="Further reading" className="mt-6 border-t border-line pt-4">
          <h3 className="text-[0.95rem] font-semibold">Further reading</h3>
          <ul className="mt-2 space-y-1">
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
      {children}
    </article>
  );
}
