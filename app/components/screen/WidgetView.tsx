import type { KnownWidget } from "@rel/core";
import { DeckReaderWidget } from "../widgets/DeckReaderWidget";
import { EmptyStateWidget } from "../widgets/EmptyStateWidget";
import { FinishWidget } from "../widgets/FinishWidget";
import { HeaderWidget } from "../widgets/HeaderWidget";
import { ShelfWidget } from "../widgets/ShelfWidget";
import { StepListWidget } from "../widgets/StepListWidget";
import { TextWidget } from "../widgets/TextWidget";

/** The widget registry: one component per widget kind. */
export function WidgetView({ widget }: { widget: KnownWidget }) {
  const { kind } = widget;
  switch (kind.case) {
    case "header":
      return <HeaderWidget widget={kind.value} />;
    case "shelf":
      return <ShelfWidget widget={kind.value} />;
    case "text":
      return <TextWidget widget={kind.value} />;
    case "deckReader":
      return <DeckReaderWidget widget={kind.value} />;
    case "finish":
      return <FinishWidget widget={kind.value} />;
    case "emptyState":
      return <EmptyStateWidget widget={kind.value} />;
    case "stepList":
      return <StepListWidget widget={kind.value} />;
    default:
      // A kind added to the contract but not drawn yet: skip it.
      return null;
  }
}
