import type { Cover } from "@rel/contracts/gateway/v1/screens_pb";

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
 * A cover drawn as the top card of a small stack: an image when there is one,
 * otherwise the title set on a tone. A deck is a stack of cards; a track is a
 * stack of decks, drawn as a deeper, wider-spaced stack.
 */
export function GeneratedCover({ cover, title, track = false }: { cover: Cover | undefined; title: string; track?: boolean }) {
  const tone = toneClass(cover?.tone ?? 0);
  const step = track ? 5 : 3.5;
  const layers = track ? [3, 2, 1] : [2, 1];
  return (
    <div className="relative aspect-[3/4] w-full">
      {/* The layers underneath: the stack says "deck" (or "track of decks"). */}
      {layers.map((n) => (
        <div
          key={n}
          aria-hidden="true"
          className={`absolute inset-0 rounded-xl ${tone}`}
          style={{ transform: `translate(${n * step}px, ${n * step}px)`, opacity: 1 - n * 0.25 }}
        />
      ))}
      <div className={`relative flex h-full flex-col justify-end overflow-hidden rounded-xl p-3.5 text-white ${tone}`}>
        {cover?.imageUrl ? (
          // eslint-disable-next-line @next/next/no-img-element -- presigned URL, unknown size
          <img src={cover.imageUrl} alt="" className="absolute inset-0 h-full w-full object-cover" loading="lazy" />
        ) : (
          <span className="font-serif text-[1.2rem] leading-[1.15] font-semibold text-balance">{title}</span>
        )}
      </div>
    </div>
  );
}
