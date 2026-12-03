/**
 * Card-by-card reading position inside a deck. Cards are numbered from 1 in
 * URLs (?card=3) and from 0 internally.
 */
export function cardIndexFromParam(param: string | null | undefined, cardCount: number): number {
  const n = Number.parseInt(param ?? "", 10);
  if (!Number.isFinite(n) || n < 1 || cardCount === 0) return 0;
  return Math.min(n, cardCount) - 1;
}

export function cardParam(index: number): string {
  return String(index + 1);
}

/** Progress after reading the card at index, 0..1. */
export function progress(index: number, cardCount: number): number {
  return cardCount === 0 ? 0 : (index + 1) / cardCount;
}

/**
 * Listening to a deck: each card's narration is a clip, played in card order.
 * Cards without a clip are passed over. clipMs[i] is card i's clip length, 0
 * when it has none.
 */
export function nextClip(clipMs: readonly number[], after: number): number {
  for (let i = after + 1; i < clipMs.length; i++) if ((clipMs[i] ?? 0) > 0) return i;
  return -1;
}

/** The first card with a clip at or after index, or -1. */
export function clipAtOrAfter(clipMs: readonly number[], index: number): number {
  return nextClip(clipMs, index - 1);
}

/** Time left to listen from card index, positionMs into its clip. */
export function listenLeftMs(clipMs: readonly number[], index: number, positionMs = 0): number {
  let left = -Math.min(positionMs, clipMs[index] ?? 0);
  for (let i = Math.max(index, 0); i < clipMs.length; i++) left += clipMs[i] ?? 0;
  return Math.max(left, 0);
}

/** "45 sec", "6 min": a listening time, rounded for a glance. */
export function listenTime(ms: number): string {
  const sec = Math.round(ms / 1000);
  return sec < 60 ? `${sec} sec` : `${Math.round(sec / 60)} min`;
}
