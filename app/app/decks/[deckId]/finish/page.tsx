import { ScreenView } from "@/components/screen/ScreenView";
import { loadScreen } from "@/lib/screens";
import { Screens } from "@rel/core";
import type { Metadata } from "next";

type Props = { params: Promise<{ deckId: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { deckId } = await params;
  return { title: (await loadScreen(Screens.deckFinish, deckId)).title };
}

export default async function DeckFinishPage({ params }: Props) {
  const { deckId } = await params;
  return (
    <main className="mx-auto max-w-[42rem] px-4 pt-12 pb-20 sm:px-8 sm:pt-16">
      <ScreenView screen={await loadScreen(Screens.deckFinish, deckId)} />
    </main>
  );
}
