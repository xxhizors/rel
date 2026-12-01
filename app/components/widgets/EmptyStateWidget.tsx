import type { EmptyStateWidget as Empty } from "@rel/contracts/gateway/v1/screens_pb";
import { ActionLink } from "../screen/ActionLink";
import { buttonClass } from "../ui/Button";

export function EmptyStateWidget({ widget }: { widget: Empty }) {
  return (
    <div className="mx-auto mt-16 max-w-[26rem] text-center">
      <p className="font-serif text-[1.3rem] leading-snug">{widget.message}</p>
      {widget.action && (
        <ActionLink action={widget.action.action} className={`mt-6 ${buttonClass("primary")}`}>
          {widget.action.label}
        </ActionLink>
      )}
    </div>
  );
}
