import { recordQuestionAtGateway } from "@/lib/gateway";
import { Code, ConnectError } from "@connectrpc/connect";

/**
 * Records a reader's question (the browser cannot reach the gateway; the
 * viewer passes it on). Body: { cardId, cardVersion, deckId, trackId?, question }.
 */
export async function POST(request: Request) {
  let body: Record<string, unknown>;
  try {
    body = await request.json();
  } catch {
    return Response.json({ error: "Send the question as JSON." }, { status: 400 });
  }
  try {
    await recordQuestionAtGateway({
      cardId: String(body.cardId ?? ""),
      cardVersion: Number(body.cardVersion ?? 0),
      deckId: String(body.deckId ?? ""),
      trackId: typeof body.trackId === "string" ? body.trackId : "",
      question: String(body.question ?? ""),
    });
    return new Response(null, { status: 204 });
  } catch (err) {
    const e = ConnectError.from(err);
    if (e.code === Code.InvalidArgument) return Response.json({ error: e.rawMessage }, { status: 400 });
    return Response.json({ error: "Could not save the question." }, { status: 502 });
  }
}
