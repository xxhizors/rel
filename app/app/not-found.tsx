import { AppHeader } from "@/components/ui/AppHeader";
import { buttonClass } from "@/components/ui/Button";
import Link from "next/link";

export default function NotFound() {
  return (
    <>
      <AppHeader />
      <main className="mx-auto mt-16 max-w-[26rem] px-4 text-center">
        <h1 className="font-serif text-[1.8rem] font-semibold">This page doesn&apos;t exist</h1>
        <p className="mt-2 text-muted">The link may be mistyped, or the page has moved.</p>
        <Link href="/" className={`mt-8 ${buttonClass("primary")}`}>
          Go to home
        </Link>
      </main>
    </>
  );
}
