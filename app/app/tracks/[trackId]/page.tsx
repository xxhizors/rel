import { AppHeader } from "@/components/ui/AppHeader";
import { ScreenView } from "@/components/screen/ScreenView";
import { loadScreen } from "@/lib/screens";
import { Screens } from "@rel/core";
import type { Metadata } from "next";

type Props = { params: Promise<{ trackId: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { trackId } = await params;
  return { title: (await loadScreen(Screens.track, { track_id: trackId })).title };
}

export default async function TrackPage({ params }: Props) {
  const { trackId } = await params;
  return (
    <>
      <AppHeader />
      <main className="mx-auto max-w-[42rem] px-4 pb-20 sm:px-8">
        <ScreenView screen={await loadScreen(Screens.track, { track_id: trackId })} />
      </main>
    </>
  );
}
