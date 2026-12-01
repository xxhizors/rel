import { cache } from "react";
import { fetchScreen } from "./gateway";

// React's cache() compares arguments by identity, so params travel as one
// string key.
const cached = cache((name: string, key: string) => fetchScreen(name, JSON.parse(key) as Record<string, string>));

/** One gateway call per screen and params per request, shared by a page and its metadata. */
export function loadScreen(name: string, params: Record<string, string | undefined> = {}) {
  const defined = Object.fromEntries(
    Object.entries(params)
      .filter((e): e is [string, string] => typeof e[1] === "string" && e[1] !== "")
      .sort(([a], [b]) => a.localeCompare(b)),
  );
  return cached(name, JSON.stringify(defined));
}
