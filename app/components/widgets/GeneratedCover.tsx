import type { Cover } from "@rel/contracts/gateway/v1/screens_pb";
import type { ReactNode } from "react";

// Literal class names so Tailwind keeps them; tone wraps with modulo, so any
// server value is safe.
const TONES = [
  "bg-tone-0", "bg-tone-1", "bg-tone-2", "bg-tone-3",
  "bg-tone-4", "bg-tone-5", "bg-tone-6", "bg-tone-7",
];

export function toneClass(tone: number): string {
  const n = TONES.length;
  return TONES[((tone % n) + n) % n]!;
}

/**
 * A cover drawn as the top card of a small stack: the title on the deck's
 * image when it has one, otherwise on its tone. A deck is a stack of cards; a track is a
 * stack of decks, drawn as a deeper, wider-spaced stack.
 */
export function GeneratedCover({
  cover,
  title,
  track = false,
  children,
}: {
  cover: Cover | undefined;
  title: string;
  track?: boolean;
  /** Drawn on top of the cover, e.g. the reader's read mark. */
  children?: ReactNode;
}) {
  const tone = toneClass(cover?.tone ?? 0);
  // Behind a picture, the stack is neutral so it never clashes with it.
  const stackTone = cover?.imageUrl ? "bg-muted" : tone;
  const step = track ? 5 : 3.5;
  const layers = track ? [3, 2, 1] : [2, 1];
  return (
    <div className="relative aspect-[4/5] w-full">
      {/* The layers underneath: the stack says "deck" (or "track of decks"). */}
      {layers.map((n) => (
        <div
          key={n}
          aria-hidden="true"
          className={`absolute inset-0 rounded-xl ${stackTone}`}
          style={{ transform: `translate(${n * step}px, ${n * step}px)`, opacity: 1 - n * 0.25 }}
        />
      ))}
      <div className={`relative flex h-full flex-col justify-end overflow-hidden rounded-xl p-3 text-white ${tone}`}>
        {cover?.imageUrl && (
          <>
            {/* eslint-disable-next-line @next/next/no-img-element -- presigned URL, unknown size */}
            <img src={cover.imageUrl} alt="" className="absolute inset-0 h-full w-full object-cover" loading="lazy" decoding="async" />
            {/* A scrim keeps the title readable on any image. */}
            <div aria-hidden="true" className="absolute inset-x-0 bottom-0 h-3/5 bg-gradient-to-t from-black/75 via-black/35 to-transparent" />
          </>
        )}
        <span className="relative line-clamp-3 font-serif text-[0.92rem] leading-[1.15] font-semibold text-balance">{title}</span>
        {children}
      </div>
    </div>
  );
}
