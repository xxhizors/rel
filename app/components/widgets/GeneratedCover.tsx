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
 * A deck's cover drawn as the top card of a small stack: an image when the
 * deck has one, otherwise the title set on the deck's tone.
 */
export function GeneratedCover({ cover, title }: { cover: Cover | undefined; title: string }) {
  const tone = toneClass(cover?.tone ?? 0);
  return (
    <div className="relative aspect-[3/4] w-full">
      {/* The cards underneath: the stack says "deck". */}
      <div aria-hidden="true" className={`absolute inset-0 translate-x-[7px] translate-y-[7px] rounded-xl opacity-35 ${tone}`} />
      <div aria-hidden="true" className={`absolute inset-0 translate-x-[3.5px] translate-y-[3.5px] rounded-xl opacity-60 ${tone}`} />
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
