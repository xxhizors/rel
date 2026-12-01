import type { Button } from "@rel/contracts/gateway/v1/screens_pb";
import { ActionLink } from "../screen/ActionLink";

/** The last tile in a row: opens the whole collection (e.g. a track's list). */
export function SeeAllTile({ button }: { button: Button }) {
  return (
    <ActionLink action={button.action} className="group block w-[7.5rem] shrink-0 rounded-xl sm:w-[9rem]">
      <div className="pr-[7px] pb-[15px]">
        <div className="flex aspect-[4/5] w-full flex-col items-center justify-center gap-2 rounded-xl border-2 border-dashed border-line px-3 text-center transition-colors group-hover:border-muted">
          <span aria-hidden="true" className="flex size-9 items-center justify-center rounded-full bg-sheet text-[1.4rem] text-ink shadow-[0_0_0_1px_var(--color-line)]">
            ›
          </span>
          <span className="font-serif text-[0.95rem] leading-snug font-semibold">{button.label}</span>
        </div>
      </div>
    </ActionLink>
  );
}
