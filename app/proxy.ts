import { isLearnerId } from "@rel/core";
import { NextResponse, type NextRequest } from "next/server";
import { LEARNER_COOKIE, LEARNER_COOKIE_MAX_AGE } from "./lib/learner";

/**
 * Gives a first-time reader an id (see lib/learner.ts). It is put on the
 * request too, so the very first page already renders for this reader and
 * the progress it records is theirs.
 */
export function proxy(request: NextRequest) {
  if (isLearnerId(request.cookies.get(LEARNER_COOKIE)?.value)) return NextResponse.next();

  const id = crypto.randomUUID();
  request.cookies.set(LEARNER_COOKIE, id);
  const response = NextResponse.next({ request: { headers: request.headers } });
  response.cookies.set({
    name: LEARNER_COOKIE,
    value: id,
    path: "/",
    httpOnly: true,
    sameSite: "lax",
    secure: request.headers.get("x-forwarded-proto") === "https" || request.nextUrl.protocol === "https:",
    maxAge: LEARNER_COOKIE_MAX_AGE,
  });
  return response;
}

export const config = {
  // Pages and the API; not media, build files or icons.
  matcher: ["/((?!_next/|media|favicon|icon|apple-icon|manifest).*)"],
};
