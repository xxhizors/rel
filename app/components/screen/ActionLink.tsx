import { resolveAction } from "@rel/core";
import type { Action } from "@rel/contracts/gateway/v1/screens_pb";
import Link from "next/link";
import type { ReactNode } from "react";

/**
 * Performs a widget's action: an app route, an external link (new tab), or
 * nothing — an unknown action renders its content without a tap target.
 */
export function ActionLink({
  action,
  className,
  children,
  label,
}: {
  action: Action | undefined;
  className?: string;
  children: ReactNode;
  label?: string;
}) {
  const to = resolveAction(action);
  switch (to.kind) {
    case "path":
      return (
        <Link href={to.path} className={className} aria-label={label}>
          {children}
        </Link>
      );
    case "external":
      return (
        <a href={to.url} className={className} aria-label={label} target="_blank" rel="noopener noreferrer">
          {children}
        </a>
      );
    default:
      return (
        <span className={className} aria-disabled="true">
          {children}
        </span>
      );
  }
}
