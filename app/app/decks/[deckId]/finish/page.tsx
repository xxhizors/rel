import { AppHeader } from "@/components/ui/AppHeader";
import { ScreenView } from "@/components/screen/ScreenView";
import { loadScreen } from "@/lib/screens";
import { Screens } from "@rel/core";
import type { Metadata } from "next";

type Props = { params: Promise<{ deckId: string }>; searchParams: Promise<{ track?: string; from?: string; later?: string }> };

async function screenParams({ params, searchParams }: Props) {
  const [{ deckId }, { track, from, later }] = await Promise.all([params, searchParams]);
  return {
    deck_id: deckId,
    track_id: typeof track === "string" ? track : undefined,
    from: typeof from === "string" ? from : undefined,
    later: typeof later === "string" ? later : undefined,
  };
}

export async function generateMetadata(props: Props): Promise<Metadata> {
  return { title: (await loadScreen(Screens.deckFinish, await screenParams(props))).title };
}

export default async function DeckFinishPage(props: Props) {
  return (
    <>
      <AppHeader />
      <main className="mx-auto max-w-[42rem] px-4 pt-8 pb-20 sm:px-8 sm:pt-12">
        <ScreenView screen={await loadScreen(Screens.deckFinish, await screenParams(props))} />
      </main>
    </>
  );
}
