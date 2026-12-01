/** Button looks, shared by links and buttons. */
export function buttonClass(kind: "primary" | "quiet"): string {
  const base =
    "inline-flex min-h-12 items-center justify-center rounded-full px-6 text-[1rem] font-semibold transition-colors disabled:opacity-40 aria-disabled:opacity-40";
  return kind === "primary"
    ? `${base} bg-signal text-on-signal hover:brightness-110`
    : `${base} border border-line bg-sheet text-ink hover:border-muted`;
}
