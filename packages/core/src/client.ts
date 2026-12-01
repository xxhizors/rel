import { createClient, type Client, type Interceptor } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { ReaderService, type RecordQuestionRequest, type Screen } from "@rel/contracts/gateway/v1/screens_pb";
import type { MessageInitShape } from "@bufbuild/protobuf";
import type { RecordQuestionRequestSchema } from "@rel/contracts/gateway/v1/screens_pb";

/**
 * The widget catalogue version this app understands. Raise it whenever the
 * app learns a new widget kind; the gateway leaves out (or replaces) widgets
 * newer than this. See frontend.md, "Compatibility rules".
 */
export const CATALOGUE_VERSION = 1;

/** Header value telling the gateway what this app supports. */
export function clientHeader(app: string): string {
  return `catalogue=${CATALOGUE_VERSION}; app=${app}`;
}

export type ReaderClient = Client<typeof ReaderService>;

export interface ReaderClientOptions {
  /** Gateway base URL, e.g. http://localhost:8080 */
  baseUrl: string;
  /** "<platform>@<version>", e.g. "web@0.1.0" */
  app: string;
  /** Override fetch (e.g. Next.js caching options, tests). */
  fetch?: typeof globalThis.fetch;
}

export function createReaderClient(opts: ReaderClientOptions): ReaderClient {
  const header = clientHeader(opts.app);
  const identify: Interceptor = (next) => (req) => {
    req.header.set("x-rel-client", header);
    return next(req);
  };
  return createClient(
    ReaderService,
    createConnectTransport({ baseUrl: opts.baseUrl, interceptors: [identify], fetch: opts.fetch }),
  );
}

/** Fetches a screen by name. Throws ConnectError on failure. */
export async function getScreen(
  client: ReaderClient,
  name: string,
  params: Record<string, string> = {},
): Promise<Screen> {
  const res = await client.getScreen({ name, params });
  if (!res.screen) throw new Error(`gateway returned no screen for ${name}`);
  return res.screen;
}

/** Records a reader's question about a card. Throws ConnectError on failure. */
export async function recordQuestion(
  client: ReaderClient,
  question: MessageInitShape<typeof RecordQuestionRequestSchema>,
): Promise<void> {
  await client.recordQuestion(question);
}

export type { RecordQuestionRequest };
