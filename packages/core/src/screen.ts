import type { Action, Screen, Widget } from "@rel/contracts/gateway/v1/screens_pb";

/** Screen names the gateway serves; app routes map one-to-one to them. */
export const Screens = {
  home: "home",
  track: "track",
  deck: "deck",
  deckFinish: "deck_finish",
} as const;

export type KnownWidget = Widget & { kind: Exclude<Widget["kind"], { case: undefined }> };

/**
 * The widgets to draw. A widget kind this app does not know arrives with no
 * kind set (its field is unknown to the generated code), and is skipped, never
 * an error.
 */
export function drawableWidgets(screen: Screen): KnownWidget[] {
  return screen.widgets.filter((w): w is KnownWidget => w.kind.case !== undefined);
}

/** Where an action goes: an app path, an external URL, or nothing (unknown action). */
export type Destination =
  | { kind: "path"; path: string }
  | { kind: "external"; url: string }
  | { kind: "none" };

/**
 * Resolves an action. OpenScreen maps to the app route for that screen;
 * OpenURL only allows http(s). Unknown screens and actions resolve to none, and
 * the app disables the tap.
 */
export function resolveAction(action: Action | undefined): Destination {
  switch (action?.kind.case) {
    case "openScreen": {
      const { name, params } = action.kind.value;
      return screenPath(name, params);
    }
    case "openUrl": {
      const url = action.kind.value.url;
      return /^https?:\/\//i.test(url) ? { kind: "external", url } : { kind: "none" };
    }
    default:
      return { kind: "none" };
  }
}

/**
 * The app route for a screen. A deck read as part of a track keeps the track
 * in the query (`?track=`), so closing and finishing return to it. A deck
 * opened from further reading keeps its way back (`?from=`), and the way
 * back opens its deck at a card (`?card=`).
 */
export function screenPath(name: string, params: Record<string, string> = {}): Destination {
  const deckId = params["deck_id"];
  const trackId = params["track_id"];
  const query = new URLSearchParams();
  if (trackId) query.set("track", trackId);
  if (params["card"]) query.set("card", params["card"]);
  if (params["from"]) query.set("from", params["from"]);
  if (params["later"]) query.set("later", params["later"]);
  const inTrack = query.size > 0 ? `?${query.toString()}` : "";
  switch (name) {
    case Screens.home:
      return { kind: "path", path: "/" };
    case Screens.track:
      return trackId ? { kind: "path", path: `/tracks/${encodeURIComponent(trackId)}` } : { kind: "none" };
    case Screens.deck:
      return deckId ? { kind: "path", path: `/decks/${encodeURIComponent(deckId)}${inTrack}` } : { kind: "none" };
    case Screens.deckFinish:
      return deckId ? { kind: "path", path: `/decks/${encodeURIComponent(deckId)}/finish${inTrack}` } : { kind: "none" };
    default:
      return { kind: "none" };
  }
}
