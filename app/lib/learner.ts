import { isLearnerId } from "@rel/core";
import { cookies } from "next/headers";

/**
 * The reader, until accounts exist: a random id in a cookie, one per device.
 * proxy.ts makes it on the first visit; pages and routes read it here. The
 * cookie is httpOnly: only the viewer's server sends it on to the gateway.
 */
export const LEARNER_COOKIE = "rel_learner";

/** About two years: reading history should outlast a browser's quiet spell. */
export const LEARNER_COOKIE_MAX_AGE = 60 * 60 * 24 * 730;

/** The reader's id, or undefined when the request has none. */
export async function learnerId(): Promise<string | undefined> {
  const value = (await cookies()).get(LEARNER_COOKIE)?.value;
  return isLearnerId(value) ? value : undefined;
}
