import type { TextWidget as Text } from "@rel/contracts/gateway/v1/screens_pb";
import { Markdown } from "../media/Markdown";

export function TextWidget({ widget }: { widget: Text }) {
  return (
    <div className="mt-6 max-w-[38rem]">
      <Markdown source={widget.markdown} />
    </div>
  );
}
