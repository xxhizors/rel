import type { DeckThumbnail as Thumbnail } from "@rel/contracts/gateway/v1/screens_pb";
import { ActionLink } from "../screen/ActionLink";
import { GeneratedCover } from "./GeneratedCover";
import { CoverMark, readLabel } from "./ReadMark";

export function DeckThumbnail({ deck }: { deck: Thumbnail }) {
  return (
    <ActionLink
      action={deck.action}
      label={[deck.title, ...readLabel(deck.readState), ...deck.facts].join(", ")}
      className="group block w-[7.5rem] shrink-0 rounded-xl sm:w-[9rem]"
    >
      <div className="pr-[7px] pb-[15px] transition-transform duration-200 group-hover:-translate-y-0.5 group-active:translate-y-0">
        <GeneratedCover cover={deck.cover} title={deck.title}>
          <CoverMark state={deck.readState} />
        </GeneratedCover>
      </div>
      <ul className="mt-0.5 flex flex-wrap gap-x-2 text-[0.8rem] leading-snug text-muted" aria-hidden="true">
        {readLabel(deck.readState).map((l) => (
          <li key="read" className="font-medium text-ink">
            {l}
          </li>
        ))}
        {deck.facts.map((f) => (
          <li key={f}>{f}</li>
        ))}
      </ul>
    </ActionLink>
  );
}
