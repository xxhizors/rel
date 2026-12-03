import { createClient, type Client, type Interceptor } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { ReaderService, type RecordQuestionRequest, type Screen } from "@rel/contracts/gateway/v1/screens_pb";
import type { MessageInitShape } from "@bufbuild/protobuf";
import type { RecordProgressRequestSchema, RecordQuestionRequestSchema } from "@rel/contracts/gateway/v1/screens_pb";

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

/**
 * Header naming the reader to the gateway. Until accounts exist it is a
 * random id the viewer keeps in a cookie (one per device); the gateway uses it
 * to show what the reader has read and to record their progress.
 */
export const LEARNER_HEADER = "x-rel-learner";

/** Whether s is an id this app could have made for a reader. */
export function isLearnerId(s: string | undefined | null): s is string {
  return typeof s === "string" && /^[A-Za-z0-9-]{16,64}$/.test(s);
}

function asLearner(learner: string | undefined): { headers?: Record<string, string> } {
  return isLearnerId(learner) ? { headers: { [LEARNER_HEADER]: learner } } : {};
}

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
  learner?: string,
): Promise<Screen> {
  const res = await client.getScreen({ name, params }, asLearner(learner));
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

/** Records that the reader is now on a card. Throws ConnectError on failure. */
export async function recordProgress(
  client: ReaderClient,
  progress: MessageInitShape<typeof RecordProgressRequestSchema>,
  learner: string,
): Promise<void> {
  await client.recordProgress(progress, asLearner(learner));
}
