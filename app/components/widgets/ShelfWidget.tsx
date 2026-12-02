import type { ShelfWidget as Shelf } from "@rel/contracts/gateway/v1/screens_pb";
import { ActionLink } from "../screen/ActionLink";
import { DeckThumbnail } from "./DeckThumbnail";
import { SeeAllTile } from "./SeeAllTile";
import { TrackThumbnail } from "./TrackThumbnail";

export function ShelfWidget({ widget }: { widget: Shelf }) {
  const { more, titleAction } = widget;
  return (
    <section className="mt-5 first-of-type:mt-1" aria-label={widget.title}>
      <h2 className="mb-3 font-serif text-[1.35rem] font-semibold">
        {titleAction ? (
          // The title opens the whole collection.
          <ActionLink action={titleAction} className="group inline-flex items-baseline gap-2 hover:underline hover:underline-offset-4">
            {widget.title}
            <span aria-hidden="true" className="text-muted transition-transform group-hover:translate-x-0.5">
              ›
            </span>
          </ActionLink>
        ) : (
          widget.title
        )}
      </h2>
      {/* Bleeds to the screen edge on phones so the next item peeks in. */}
      <div className="shelf-track -mx-4 flex gap-3 overflow-x-auto px-4 pb-2 sm:-mx-0 sm:gap-4 sm:px-0">
        {widget.items.map((item) => {
          switch (item.kind.case) {
            case "deck":
              return <DeckThumbnail key={"d:" + item.kind.value.deckId} deck={item.kind.value} />;
            case "track":
              return <TrackThumbnail key={"t:" + item.kind.value.trackId} track={item.kind.value} />;
            default:
              return null; // an item kind this app does not know
          }
        })}
        {more && <SeeAllTile button={more} />}
      </div>
    </section>
  );
}
