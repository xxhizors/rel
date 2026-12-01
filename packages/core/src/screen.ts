import type { Action, Screen, Widget } from "@rel/contracts/gateway/v1/screens_pb";

/** Screen names the gateway serves; app routes map one-to-one to them. */
export const Screens = {
  home: "home",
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

export function screenPath(name: string, params: Record<string, string> = {}): Destination {
  const deckId = params["deck_id"];
  switch (name) {
    case Screens.home:
      return { kind: "path", path: "/" };
    case Screens.deck:
      return deckId ? { kind: "path", path: `/decks/${encodeURIComponent(deckId)}` } : { kind: "none" };
    case Screens.deckFinish:
      return deckId ? { kind: "path", path: `/decks/${encodeURIComponent(deckId)}/finish` } : { kind: "none" };
    default:
      return { kind: "none" };
  }
}
