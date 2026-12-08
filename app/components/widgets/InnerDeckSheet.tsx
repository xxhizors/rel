"use client";

import type { Screen } from "@rel/contracts/gateway/v1/screens_pb";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef } from "react";
import { lockScroll } from "@/lib/scroll-lock";
import { ScreenView } from "../screen/ScreenView";
import { closeInner } from "@/lib/inner";
import { DeckReaderWidget } from "./DeckReaderWidget";

/** A downward drag on the handle longer than this closes the sheet. */
const CLOSE_DRAG_PX = 80;

/**
 * A further-reading deck read over the deck that links to it: the deck
 * underneath stays where it was, dimmed behind the sheet, and closing the
 * sheet (back from the first card, past the last, the back link, a drag down
 * on the handle, or the browser's back) returns to it.
 */
export function InnerDeckSheet({ screen }: { screen: Screen }) {
  const router = useRouter();
  const close = useCallback(() => closeInner(router), [router]);
  const reader = screen.widgets.find((w) => w.kind.case === "deckReader");
  const drag = useRef<number | null>(null);

  useEffect(() => {
    const unlock = lockScroll();
    return unlock;
  }, []);

  return (
    <div className="fixed inset-0 z-20">
      <button type="button" aria-label="Close" tabIndex={-1} onClick={close} className="absolute inset-0 cursor-default bg-ink/40" />
      <div
        role="dialog"
        aria-modal="true"
        aria-label={screen.title}
        data-sheet-scroll=""
        className="absolute inset-x-0 top-[6dvh] bottom-0 mx-auto max-w-[46rem] animate-[sheet-in_220ms_ease-out] overflow-y-auto overscroll-contain rounded-t-2xl bg-paper shadow-[0_-8px_32px_-12px_rgb(0_0_0/0.35)]"
      >
        <div
          aria-hidden="true"
          className="sticky top-0 z-20 flex h-5 cursor-grab touch-none items-center justify-center bg-paper"
          onPointerDown={(e) => (drag.current = e.clientY)}
          onPointerUp={(e) => {
            if (drag.current !== null && e.clientY - drag.current > CLOSE_DRAG_PX) close();
            drag.current = null;
          }}
        >
          <span className="h-1 w-10 rounded-full bg-line" />
        </div>
        {reader?.kind.case === "deckReader" ? (
          <DeckReaderWidget widget={reader.kind.value} inner={{ onLeave: close }} />
        ) : (
          <div className="px-4 pb-10">
            <ScreenView screen={screen} />
          </div>
        )}
      </div>
    </div>
  );
}
