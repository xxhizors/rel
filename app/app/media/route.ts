import { mediaSourceUrl } from "@/lib/media";

/**
 * Serves a media file from storage for a signed URL the gateway issued (see
 * lib/media.ts). Media files never change, so browsers may cache them.
 */
export async function GET(request: Request) {
  const source = mediaSourceUrl(new URL(request.url).searchParams.get("u"));
  if (!source) return new Response("Not a media link this viewer serves.", { status: 400 });

  const upstream = await fetch(source, { cache: "no-store" });
  if (!upstream.ok || !upstream.body) {
    return new Response(null, { status: upstream.status === 403 ? 410 : upstream.status });
  }
  const headers = new Headers({ "Cache-Control": "public, max-age=86400, immutable" });
  for (const name of ["content-type", "content-length", "etag", "last-modified"]) {
    const value = upstream.headers.get(name);
    if (value) headers.set(name, value);
  }
  return new Response(upstream.body, { status: 200, headers });
}
