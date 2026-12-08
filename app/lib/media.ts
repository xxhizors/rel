import type { Screen } from "@rel/contracts/gateway/v1/screens_pb";

/**
 * Media links from the gateway are presigned storage URLs. Browsers may not
 * reach storage directly (locally it is localhost; behind the tunnel, a phone
 * only reaches the viewer), so the viewer serves media itself: links are
 * rewritten to /media?u=…, and that route fetches the signed URL server-side.
 * Later a CDN in front of storage replaces this.
 */

/** Where media may be fetched from: storage's address and the assets folder. */
export const MEDIA_SOURCE = process.env.REL_MEDIA_SOURCE ?? "http://localhost:8333/rel-media/assets/";

/** The viewer path serving a signed media URL. */
export function proxiedMediaPath(signedUrl: string): string {
  return "/media?u=" + Buffer.from(signedUrl, "utf8").toString("base64url");
}

/**
 * The signed URL a /media request asks for, or null when it is not one the
 * viewer serves (not under MEDIA_SOURCE, or not a valid URL). This keeps the
 * route from fetching anything else; storage still checks the signature.
 */
export function mediaSourceUrl(param: string | null, source: string = MEDIA_SOURCE): string | null {
  if (!param) return null;
  let url: URL;
  try {
    url = new URL(Buffer.from(param, "base64url").toString("utf8"));
  } catch {
    return null;
  }
  const base = new URL(source);
  if (url.origin !== base.origin || !url.pathname.startsWith(base.pathname) || url.pathname.includes("..")) return null;
  return url.toString();
}

/**
 * Rewrites every media link in a screen (deck covers, track covers, card
 * media, further-reading covers) to the viewer's /media route. The screen is the caller's own fresh
 * copy from the gateway, so it is changed in place.
 */
export function proxyScreenMedia(screen: Screen): Screen {
  for (const w of screen.widgets) {
    switch (w.kind.case) {
      case "shelf":
        for (const item of w.kind.value.items) {
          const cover = item.kind.value?.cover;
          if (cover?.imageUrl) cover.imageUrl = proxiedMediaPath(cover.imageUrl);
        }
        break;
      case "deckReader": {
        const urls = w.kind.value.assetUrls;
        for (const id of Object.keys(urls)) urls[id] = proxiedMediaPath(urls[id]!);
        for (const card of w.kind.value.cards) {
          for (const f of card.furtherDecks) {
            const cover = f.deck?.cover;
            if (cover?.imageUrl) cover.imageUrl = proxiedMediaPath(cover.imageUrl);
          }
        }
        break;
      }
    }
  }
  return screen;
}
