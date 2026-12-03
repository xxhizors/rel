/**
 * Reports the reader's page turns to the viewer (/api/progress), which passes
 * them to the gateway. Each report is sent at once, with keepalive, so a turn
 * just before leaving the page is not lost; the viewer applies one reader's
 * reports one at a time, in the order they arrive (see the route). A failed
 * report is dropped: reading never waits on it.
 */
export type Progress = {
  deckId: string;
  deckVersion: number;
  cardIds: string[];
  cardId: string;
  secondsOnCard: number;
  finish?: boolean;
};

export function sendProgress(p: Progress): Promise<void> {
  return fetch("/api/progress", {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify(p),
    keepalive: true,
  }).then(
    () => undefined,
    () => undefined,
  );
}

/**
 * Time on the card on screen, counting only while the page is visible: a tab
 * left in the background is not reading.
 */
export class CardClock {
  private start = Date.now();
  private hiddenAt: number | null = null;

  hidden(now = Date.now()) {
    this.hiddenAt ??= now;
  }

  visible(now = Date.now()) {
    if (this.hiddenAt !== null) this.start += now - this.hiddenAt;
    this.hiddenAt = null;
  }

  /** Seconds on the card so far, then starts timing the next one. */
  lap(now = Date.now()): number {
    const end = this.hiddenAt ?? now;
    const secs = Math.max(0, Math.round((end - this.start) / 1000));
    this.start = now;
    if (this.hiddenAt !== null) this.hiddenAt = now;
    return secs;
  }
}
