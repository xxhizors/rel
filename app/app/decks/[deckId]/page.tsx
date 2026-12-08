import { ScreenView } from "@/components/screen/ScreenView";
import { loadScreen } from "@/lib/screens";
import { Screens } from "@rel/core";
import type { Metadata } from "next";

// ?track= is the track the deck is read as part of; ?from= is the way back
// to the deck whose further reading opened it; ?card= is read by the reader
// in the browser.
type Props = { params: Promise<{ deckId: string }>; searchParams: Promise<{ track?: string; from?: string }> };

async function screenParams({ params, searchParams }: Props) {
  const [{ deckId }, { track, from }] = await Promise.all([params, searchParams]);
  return {
    deck_id: deckId,
    track_id: typeof track === "string" ? track : undefined,
    from: typeof from === "string" ? from : undefined,
  };
}

export async function generateMetadata(props: Props): Promise<Metadata> {
  return { title: (await loadScreen(Screens.deck, await screenParams(props))).title };
}

export default async function DeckPage(props: Props) {
  // The reader draws its own full-screen layout.
  return <ScreenView screen={await loadScreen(Screens.deck, await screenParams(props))} />;
}
