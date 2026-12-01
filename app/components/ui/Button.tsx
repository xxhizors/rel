/**
 * Button looks, shared by links and buttons. Compact buttons use less side
 * padding, for bars that must fit the narrowest phones (320px).
 */
export function buttonClass(kind: "primary" | "quiet", size: "regular" | "compact" = "regular"): string {
  const pad = size === "compact" ? "px-4" : "px-6";
  const base = `inline-flex min-h-12 items-center justify-center rounded-full ${pad} text-[1rem] font-semibold whitespace-nowrap transition-colors disabled:opacity-40 aria-disabled:opacity-40`;
  return kind === "primary"
    ? `${base} bg-signal text-on-signal hover:brightness-110`
    : `${base} border border-line bg-sheet text-ink hover:border-muted`;
}
