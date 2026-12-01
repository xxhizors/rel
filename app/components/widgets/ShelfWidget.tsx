import type { ShelfWidget as Shelf } from "@rel/contracts/gateway/v1/screens_pb";
import { DeckThumbnail } from "./DeckThumbnail";
import { TrackThumbnail } from "./TrackThumbnail";

export function ShelfWidget({ widget }: { widget: Shelf }) {
  return (
    <section className="mt-8" aria-label={widget.title}>
      <h2 className="mb-3.5 font-serif text-[1.35rem] font-semibold">{widget.title}</h2>
      {/* Bleeds to the screen edge on phones so the next item peeks in. */}
      <div className="shelf-track -mx-4 flex gap-4 overflow-x-auto px-4 pb-2 sm:-mx-0 sm:px-0">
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
      </div>
    </section>
  );
}
