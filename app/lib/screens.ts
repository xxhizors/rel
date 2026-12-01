import { cache } from "react";
import { fetchScreen } from "./gateway";

/** One gateway call per request, shared by a page and its metadata. */
export const loadScreen = cache((name: string, deckId?: string) =>
  fetchScreen(name, deckId ? { deck_id: deckId } : {}),
);
