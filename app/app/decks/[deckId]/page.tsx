import { ScreenView } from "@/components/screen/ScreenView";
import { loadScreen } from "@/lib/screens";
import { Screens } from "@rel/core";
import type { Metadata } from "next";

type Props = { params: Promise<{ deckId: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { deckId } = await params;
  return { title: (await loadScreen(Screens.deck, deckId)).title };
}

export default async function DeckPage({ params }: Props) {
  const { deckId } = await params;
  // The reader draws its own full-screen layout.
  return <ScreenView screen={await loadScreen(Screens.deck, deckId)} />;
}
