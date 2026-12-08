import { ScreenView } from "@/components/screen/ScreenView";
import { InnerDeckSheet } from "@/components/widgets/InnerDeckSheet";
import { loadScreen } from "@/lib/screens";
import { Screens } from "@rel/core";
import type { Metadata } from "next";

// ?track= is the track the deck is read as part of; ?from= is the way back
// to the deck whose further reading opened it; ?card= is read by the reader
// in the browser. ?inner= is a further-reading deck read over this one, in a
// sheet, at ?inner_card=; ?later= are decks chosen to read after this one.
type Search = { track?: string; from?: string; card?: string; inner?: string };
type Props = { params: Promise<{ deckId: string }>; searchParams: Promise<Search> };

const str = (v: unknown) => (typeof v === "string" && v !== "" ? v : undefined);

async function screenParams({ params, searchParams }: Props) {
  const [{ deckId }, search] = await Promise.all([params, searchParams]);
  return { deck_id: deckId, track_id: str(search.track), from: str(search.from) };
}

/**
 * The deck read over this one: its way back is this deck's card (and this
 * deck's own way back), the same trail a further-reading link carries.
 */
async function innerParams({ params, searchParams }: Props) {
  const [{ deckId }, search] = await Promise.all([params, searchParams]);
  const inner = str(search.inner);
  if (!inner || inner === deckId) return undefined;
  const card = Math.max(Number.parseInt(str(search.card) ?? "", 10) || 1, 1);
  const here = [deckId, String(card), str(search.track)].filter(Boolean).join(".");
  return { deck_id: inner, from: [str(search.from), here].filter(Boolean).join(",") };
}

export async function generateMetadata(props: Props): Promise<Metadata> {
  return { title: (await loadScreen(Screens.deck, await screenParams(props))).title };
}

export default async function DeckPage(props: Props) {
  const inner = await innerParams(props);
  const [screen, innerScreen] = await Promise.all([
    loadScreen(Screens.deck, await screenParams(props)),
    inner ? loadScreen(Screens.deck, inner) : undefined,
  ]);
  // The reader draws its own full-screen layout.
  return (
    <>
      <ScreenView screen={screen} />
      {innerScreen && <InnerDeckSheet key={inner?.deck_id} screen={innerScreen} />}
    </>
  );
}
