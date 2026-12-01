import { ScreenView } from "@/components/screen/ScreenView";
import { loadScreen } from "@/lib/screens";
import { Screens } from "@rel/core";

export default async function HomePage() {
  const screen = await loadScreen(Screens.home);
  return (
    <main className="mx-auto max-w-5xl px-4 pb-20 sm:px-8">
      <ScreenView screen={screen} />
    </main>
  );
}
