import Link from "next/link";

type Props = {
  /** What the screen is: a title, or a link up to where the reader came from. */
  children?: React.ReactNode;
  /** Small things on the right: a position, and later search, profile, … */
  end?: React.ReactNode;
  /** Shown under the bar, e.g. a progress bar. */
  below?: React.ReactNode;
};

/**
 * The bar at the top of a screen: REL on the left always goes home; the
 * middle names the screen; the right holds the screen's own controls.
 */
export function AppHeader({ children, end, below }: Props) {
  return (
    <header className="sticky top-0 z-10 bg-paper/90 backdrop-blur supports-[backdrop-filter]:bg-paper/75">
      <div className="mx-auto flex max-w-[42rem] items-center gap-3 px-4 pt-2.5 pb-2">
        <Link
          href="/"
          aria-label="Home"
          className="-ml-1 inline-flex min-h-11 shrink-0 items-center rounded-md px-1 font-serif text-[1.15rem] font-bold tracking-tight hover:text-signal"
        >
          REL
        </Link>
        <div className="min-w-0 flex-1">{children}</div>
        {end && <div className="shrink-0">{end}</div>}
      </div>
      {below}
    </header>
  );
}
