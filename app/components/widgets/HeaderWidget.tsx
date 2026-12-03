import type { HeaderWidget as Header } from "@rel/contracts/gateway/v1/screens_pb";
import { ActionLink } from "../screen/ActionLink";
import { buttonClass } from "../ui/Button";

export function HeaderWidget({ widget }: { widget: Header }) {
  return (
    <header className="pt-4 pb-6 sm:pt-8">
      {widget.back && (
        <ActionLink
          action={widget.back}
          className="mb-6 inline-flex min-h-11 items-center gap-2 text-[0.95rem] text-muted hover:text-ink"
        >
          <span aria-hidden="true">‹</span> Back
        </ActionLink>
      )}
      <h1 className="font-serif text-[2.6rem] leading-[1.05] font-semibold tracking-[-0.02em] text-balance sm:text-[3.4rem]">
        {widget.title}
      </h1>
      {widget.subtitle && <p className="mt-2 text-[1.05rem] text-muted">{widget.subtitle}</p>}
      {widget.action && (
        <ActionLink action={widget.action.action} className={`${buttonClass("primary")} mt-5 max-w-full`}>
          <span className="truncate">{widget.action.label}</span>
        </ActionLink>
      )}
    </header>
  );
}
