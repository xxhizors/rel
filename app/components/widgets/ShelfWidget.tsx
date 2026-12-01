import type { ShelfWidget as Shelf } from "@rel/contracts/gateway/v1/screens_pb";
import { DeckThumbnail } from "./DeckThumbnail";

export function ShelfWidget({ widget }: { widget: Shelf }) {
  return (
    <section className="mt-8" aria-label={widget.title}>
      <h2 className="mb-3.5 font-serif text-[1.35rem] font-semibold">{widget.title}</h2>
      {/* Bleeds to the screen edge on phones so the next deck peeks in. */}
      <div className="shelf-track -mx-4 flex gap-4 overflow-x-auto px-4 pb-2 sm:-mx-0 sm:px-0">
        {widget.decks.map((d) => (
          <DeckThumbnail key={d.deckId} deck={d} />
        ))}
      </div>
    </section>
  );
}
