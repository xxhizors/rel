import type { TrackThumbnail as Thumbnail } from "@rel/contracts/gateway/v1/screens_pb";
import { ActionLink } from "../screen/ActionLink";
import { GeneratedCover } from "./GeneratedCover";
import { CoverMark, readLabel } from "./ReadMark";

/** A track (e.g. a series of parts) shown as one tile on a shelf. */
export function TrackThumbnail({ track }: { track: Thumbnail }) {
  return (
    <ActionLink
      action={track.action}
      label={[track.title, ...readLabel(track.readState), ...track.facts].join(", ")}
      className="group block w-[7.5rem] shrink-0 rounded-xl sm:w-[9rem]"
    >
      <div className="pr-[15px] pb-[15px] transition-transform duration-200 group-hover:-translate-y-0.5 group-active:translate-y-0">
        <GeneratedCover cover={track.cover} title={track.title} track>
          <CoverMark state={track.readState} />
        </GeneratedCover>
      </div>
      <ul className="mt-0.5 flex flex-wrap gap-x-2 text-[0.8rem] leading-snug text-muted" aria-hidden="true">
        {readLabel(track.readState).map((l) => (
          <li key="read" className="font-medium text-ink">
            {l}
          </li>
        ))}
        {track.facts.map((f) => (
          <li key={f}>{f}</li>
        ))}
      </ul>
    </ActionLink>
  );
}
