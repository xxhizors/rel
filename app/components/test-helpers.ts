import { create } from "@bufbuild/protobuf";
import { ActionSchema } from "@rel/contracts/gateway/v1/screens_pb";

export const openScreen = (name: string, params: Record<string, string> = {}) =>
  create(ActionSchema, { kind: { case: "openScreen", value: { name, params } } });
