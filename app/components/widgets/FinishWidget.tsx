import type { FinishWidget as Finish } from "@rel/contracts/gateway/v1/screens_pb";
import { ActionLink } from "../screen/ActionLink";
import { buttonClass } from "../ui/Button";

/** The end of a deck: what was read, optional self-test, what next. */
export function FinishWidget({ widget }: { widget: Finish }) {
  return (
    <section className="max-w-[38rem]" aria-labelledby="finish-title">
      <h2 id="finish-title" className="font-serif text-[1.9rem] leading-tight font-semibold text-balance">
        {widget.title}
      </h2>
      {widget.message && <p className="mt-2 text-muted">{widget.message}</p>}

      {widget.checks.length > 0 && (
        <div className="mt-10">
          <h3 className="font-serif text-[1.25rem] font-semibold">Test yourself</h3>
          <p className="mt-1 text-[0.95rem] text-muted">Answer in your head, then check.</p>
          <ol className="mt-4 space-y-3">
            {widget.checks.map((c, i) => (
              <li key={c.id} className="rounded-xl border border-line bg-sheet p-4">
                <p className="font-serif text-[1.08rem] leading-snug">
                  <span className="mr-2 text-muted">{i + 1}.</span>
                  {c.prompt}
                </p>
                <details className="group mt-3">
                  <summary className="inline-flex min-h-11 cursor-pointer list-none items-center text-[0.95rem] font-semibold text-signal [&::-webkit-details-marker]:hidden">
                    <span className="group-open:hidden">Show answer</span>
                    <span className="hidden group-open:inline">Hide answer</span>
                  </summary>
                  <p className="mt-1 font-serif text-[1.05rem] leading-relaxed">{c.answer}</p>
                </details>
              </li>
            ))}
          </ol>
        </div>
      )}

      {widget.actions.length > 0 && (
        <div className="mt-10 flex flex-wrap gap-3">
          {widget.actions.map((b, i) => (
            <ActionLink key={b.label} action={b.action} className={buttonClass(i === 0 ? "primary" : "quiet")}>
              {b.label}
            </ActionLink>
          ))}
        </div>
      )}
    </section>
  );
}
