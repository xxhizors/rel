import type { ReadState } from "@rel/contracts/gateway/v1/screens_pb";

/** Share of a deck or track done, 0..1; a started one always shows a sliver. */
export function doneShare(state: ReadState): number {
  if (state.total <= 0) return 0;
  return Math.max(state.done / state.total, 0.06);
}

export function Check({ className }: { className: string }) {
  return (
    <svg viewBox="0 0 24 24" className={className} aria-hidden="true">
      <path fill="currentColor" d="M9.5 16.2 5.3 12l-1.4 1.4 5.6 5.6L20.1 8.4 18.7 7z" />
    </svg>
  );
}

/**
 * Drawn on a cover: a tick when read, and a thin line along the bottom edge
 * for how far a reading in progress has got. Nothing when unread.
 */
export function CoverMark({ state }: { state: ReadState | undefined }) {
  if (!state) return null;
  return (
    <>
      {state.read && (
        <span className="absolute top-2 right-2 inline-flex size-6 items-center justify-center rounded-full bg-white/95 text-neutral-900 shadow-sm">
          <Check className="size-4" />
        </span>
      )}
      {state.inProgress && (
        <span className="absolute inset-x-0 bottom-0 h-1 bg-white/30" aria-hidden="true">
          <span className="block h-full bg-white" style={{ width: `${doneShare(state) * 100}%` }} />
        </span>
      )}
    </>
  );
}

/**
 * Beside a track's step: a filled tick when read, a ring filled as far as a
 * reading has got when in progress, nothing when unread.
 */
export function StepMark({ state }: { state: ReadState | undefined }) {
  if (!state || (!state.read && !state.inProgress)) return null;
  if (state.read) {
    return (
      <span className="inline-flex size-6 shrink-0 items-center justify-center rounded-full bg-signal text-on-signal" aria-hidden="true">
        <Check className="size-4" />
      </span>
    );
  }
  const r = 9;
  const c = 2 * Math.PI * r;
  return (
    <svg viewBox="0 0 24 24" className="size-6 shrink-0 -rotate-90 text-signal" aria-hidden="true">
      <circle cx="12" cy="12" r={r} fill="none" stroke="currentColor" strokeOpacity="0.2" strokeWidth="3" />
      <circle cx="12" cy="12" r={r} fill="none" stroke="currentColor" strokeWidth="3" strokeDasharray={`${doneShare(state) * c} ${c}`} strokeLinecap="round" />
    </svg>
  );
}

/** The state in words, for the facts line and screen readers. */
export function readLabel(state: ReadState | undefined): string[] {
  return state?.label ? [state.label] : [];
}
