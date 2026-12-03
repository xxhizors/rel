import type { StepListWidget as StepList } from "@rel/contracts/gateway/v1/screens_pb";
import { ActionLink } from "../screen/ActionLink";
import { readLabel, StepMark } from "./ReadMark";

/** A track's parts in reading order, numbered like the episodes of a series. */
export function StepListWidget({ widget }: { widget: StepList }) {
  return (
    <ol className="mt-2 max-w-[42rem] divide-y divide-line border-y border-line">
      {widget.steps.map((step) => (
        <li key={step.number}>
          <ActionLink
            action={step.action}
            label={[`Part ${step.number}`, step.title, ...readLabel(step.readState), ...step.facts].join(", ")}
            className="group flex min-h-16 items-center gap-4 py-4 hover:bg-sheet"
          >
            <span aria-hidden="true" className="w-9 shrink-0 text-right font-serif text-[1.6rem] leading-none font-semibold text-muted tabular-nums">
              {step.number}
            </span>
            <span className="min-w-0 flex-1">
              <span className="block font-serif text-[1.15rem] leading-snug font-semibold group-hover:underline group-hover:underline-offset-4">
                {step.title}
              </span>
              <span className="mt-0.5 flex flex-wrap gap-x-3 text-[0.9rem] text-muted">
                {readLabel(step.readState).map((l) => (
                  <span key="read" className="font-medium text-ink">
                    {l}
                  </span>
                ))}
                {step.isTrack && <span>Track</span>}
                {step.facts.map((f) => (
                  <span key={f}>{f}</span>
                ))}
              </span>
            </span>
            <StepMark state={step.readState} />
            <span aria-hidden="true" className="pr-1 text-[1.3rem] text-muted">
              ›
            </span>
          </ActionLink>
        </li>
      ))}
    </ol>
  );
}
