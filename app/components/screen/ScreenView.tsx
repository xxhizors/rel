import { drawableWidgets } from "@rel/core";
import type { Screen } from "@rel/contracts/gateway/v1/screens_pb";
import { WidgetView } from "./WidgetView";

/** Draws a screen's widgets top to bottom, skipping kinds this app does not know. */
export function ScreenView({ screen }: { screen: Screen }) {
  return (
    <>
      {drawableWidgets(screen).map((w) => (
        <WidgetView key={w.id} widget={w} />
      ))}
    </>
  );
}
