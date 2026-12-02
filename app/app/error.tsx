"use client";

import { AppHeader } from "@/components/ui/AppHeader";
import { buttonClass } from "@/components/ui/Button";

/** Shown when the gateway cannot be reached or fails. */
export default function ErrorPage({ reset }: { error: Error; reset: () => void }) {
  return (
    <>
      <AppHeader />
      <main className="mx-auto mt-16 max-w-[26rem] px-4 text-center">
        <h1 className="font-serif text-[1.8rem] font-semibold">REL can&apos;t load this right now</h1>
        <p className="mt-2 text-muted">Check your connection, then try again.</p>
        <button type="button" onClick={reset} className={`mt-8 ${buttonClass("primary")}`}>
          Try again
        </button>
      </main>
    </>
  );
}
