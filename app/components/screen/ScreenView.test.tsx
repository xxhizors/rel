import { create } from "@bufbuild/protobuf";
import { ScreenSchema, WidgetSchema } from "@rel/contracts/gateway/v1/screens_pb";
import { render, screen } from "@testing-library/react";
import { expect, it } from "vitest";
import { ScreenView } from "./ScreenView";

it("draws known widgets in order and skips unknown kinds", () => {
  const s = create(ScreenSchema, {
    widgets: [
      create(WidgetSchema, { id: "h", kind: { case: "header", value: { title: "REL", subtitle: "Read" } } }),
      create(WidgetSchema, { id: "from-a-newer-catalogue" }),
      create(WidgetSchema, { id: "t", kind: { case: "text", value: { markdown: "Hello **there**" } } }),
    ],
  });
  const { container } = render(<ScreenView screen={s} />);
  expect(screen.getByRole("heading", { level: 1, name: "REL" })).toBeTruthy();
  expect(screen.getByText("there").tagName).toBe("STRONG");
  expect(container.textContent).toBe("RELReadHello there");
});
