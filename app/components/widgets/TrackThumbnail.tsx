import type { TrackThumbnail as Thumbnail } from "@rel/contracts/gateway/v1/screens_pb";
import { ActionLink } from "../screen/ActionLink";
import { GeneratedCover } from "./GeneratedCover";

/** A track (e.g. a series of parts) shown as one tile on a shelf. */
export function TrackThumbnail({ track }: { track: Thumbnail }) {
  return (
    <ActionLink
      action={track.action}
      label={[track.title, ...track.facts].join(", ")}
      className="group block w-[9.5rem] shrink-0 rounded-xl sm:w-[11rem]"
    >
      <div className="pr-[15px] pb-[15px] transition-transform duration-200 group-hover:-translate-y-0.5 group-active:translate-y-0">
        <GeneratedCover cover={track.cover} title={track.title} track />
      </div>
      <ul className="mt-1 flex flex-wrap gap-x-3 text-[0.9rem] text-muted" aria-hidden="true">
        {track.facts.map((f) => (
          <li key={f}>{f}</li>
        ))}
      </ul>
    </ActionLink>
  );
}
