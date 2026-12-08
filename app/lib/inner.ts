/**
 * A further-reading deck read over the current one lives in the URL
 * (?inner=<deck>&inner_card=<n>), so a reload or a shared link shows the same
 * sheet and the browser's back button closes it. Decks chosen to read after
 * this one are in ?later=, so the finish screen can offer them.
 */

type Router = {
  push: (href: string, options?: { scroll?: boolean }) => void;
  replace: (href: string, options?: { scroll?: boolean }) => void;
  back: () => void;
};

export const INNER = "inner";
export const INNER_CARD = "inner_card";
export const LATER = "later";

/** The sheet this page opened itself, so closing it can go back instead of adding history. */
let pushed: string | null = null;

function here(): URL {
  return new URL(window.location.href);
}

function path(url: URL): string {
  return url.pathname + url.search;
}

/** Opens a deck in a sheet over the current one, at its first card or where the reader left off. */
export function openInner(router: Router, deckId: string) {
  const url = here();
  url.searchParams.set(INNER, deckId);
  url.searchParams.delete(INNER_CARD);
  pushed = deckId;
  router.push(path(url), { scroll: false });
}

/** Closes the sheet: back through history when this page opened it, otherwise by dropping it from the URL. */
export function closeInner(router: Router) {
  const url = here();
  if (pushed !== null && pushed === url.searchParams.get(INNER)) {
    pushed = null;
    router.back();
    return;
  }
  url.searchParams.delete(INNER);
  url.searchParams.delete(INNER_CARD);
  router.replace(path(url), { scroll: false });
}

export function parseLater(param: string | null | undefined): string[] {
  return (param ?? "").split(",").filter((id) => id !== "");
}

/** Adds a deck to read after this one, keeping the order chosen. */
export function addLater(deckId: string) {
  const url = here();
  const later = parseLater(url.searchParams.get(LATER));
  if (later.includes(deckId)) return;
  url.searchParams.set(LATER, [...later, deckId].join(","));
  window.history.replaceState(null, "", url);
}

/** A path with the decks to read later added, for the finish screen. */
export function withLater(target: string, later: string[]): string {
  if (later.length === 0) return target;
  const url = new URL(target, "http://x");
  url.searchParams.set(LATER, later.join(","));
  return url.pathname + url.search;
}
