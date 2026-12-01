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
