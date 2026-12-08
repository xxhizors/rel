import { AppHeader } from "@/components/ui/AppHeader";
import { ScreenView } from "@/components/screen/ScreenView";
import { loadScreen } from "@/lib/screens";
import { Screens } from "@rel/core";

export default async function HomePage() {
  const screen = await loadScreen(Screens.home);
  return (
    <>
      <AppHeader wide>
        {/* Where the reader puts the deck title. */}
        <p className="truncate border-l border-line pl-3 font-serif text-[1rem] font-semibold text-muted">Read, evaluate, learn</p>
      </AppHeader>
      <main className="mx-auto max-w-5xl px-4 pb-20 sm:px-8">
        {/* The bar shows REL; this names the page for screen readers. */}
        <h1 className="sr-only">REL</h1>
        <ScreenView screen={screen} />
      </main>
    </>
  );
}
