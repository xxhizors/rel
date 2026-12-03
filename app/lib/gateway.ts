// Server-side access to the gateway. Pages call fetchScreen; the browser
// never needs the gateway address for server-rendered screens.
import { Code, ConnectError } from "@connectrpc/connect";
import { createReaderClient, getScreen, recordProgress, recordQuestion } from "@rel/core";
import type { Screen } from "@rel/contracts/gateway/v1/screens_pb";
import { notFound } from "next/navigation";
import { proxyScreenMedia } from "./media";
import { connection } from "next/server";
import { learnerId } from "./learner";

const APP = "web@0.1.0";

const client = createReaderClient({
  baseUrl: process.env.REL_GATEWAY_URL ?? "http://localhost:8080",
  app: APP,
});

/**
 * Fetches a screen at request time (screens are personal and fresh later, so
 * they are never prerendered). Unknown screens become the 404 page; other
 * failures reach the route's error boundary.
 */
export async function fetchScreen(name: string, params: Record<string, string> = {}): Promise<Screen> {
  await connection();
  try {
    return proxyScreenMedia(await getScreen(client, name, params, await learnerId()));
  } catch (err) {
    if (ConnectError.from(err).code === Code.NotFound) notFound();
    throw err;
  }
}

/** Passes a reader's question to the gateway. Throws ConnectError on failure. */
export async function recordQuestionAtGateway(question: Parameters<typeof recordQuestion>[1]): Promise<void> {
  await recordQuestion(client, question);
}

/** Passes the reader's page turn to the gateway. Throws ConnectError on failure. */
export async function recordProgressAtGateway(
  progress: Parameters<typeof recordProgress>[1],
  learner: string,
): Promise<void> {
  await recordProgress(client, progress, learner);
}
