import { recordProgressAtGateway } from "@/lib/gateway";
import { learnerId } from "@/lib/learner";
import { Code, ConnectError } from "@connectrpc/connect";

/**
 * One reader's reports, applied one at a time in the order they arrived: the
 * browser sends each page turn at once, and "next" only completes a card when
 * it follows the card before it. A report takes its place in line before its
 * body is read. (One viewer process; with several, the gateway would need to
 * order them instead.)
 */
const lanes = new Map<string, Promise<unknown>>();

function inOrder<T>(learner: string, work: () => Promise<T>): Promise<T> {
  const run = (lanes.get(learner) ?? Promise.resolve()).then(work, work);
  const lane = run.catch(() => undefined);
  lanes.set(learner, lane);
  void lane.then(() => {
    if (lanes.get(learner) === lane) lanes.delete(learner);
  });
  return run;
}

/**
 * Records the reader's page turn (the browser cannot reach the gateway; the
 * viewer passes it on, naming the reader from their cookie). Body:
 * { deckId, deckVersion, cardIds, cardId, secondsOnCard, finish? }.
 */
export async function POST(request: Request) {
  const learner = await learnerId();
  if (!learner) return Response.json({ error: "No reader: reload the page." }, { status: 400 });
  return inOrder(learner, () => record(request, learner));
}

async function record(request: Request, learner: string): Promise<Response> {
  let body: Record<string, unknown>;
  try {
    body = await request.json();
  } catch {
    return Response.json({ error: "Send the progress as JSON." }, { status: 400 });
  }
  try {
    await recordProgressAtGateway(
      {
        deckId: String(body.deckId ?? ""),
        deckVersion: Number(body.deckVersion ?? 0),
        cardIds: Array.isArray(body.cardIds) ? body.cardIds.map(String) : [],
        cardId: String(body.cardId ?? ""),
        secondsOnCard: BigInt(Math.max(0, Math.round(Number(body.secondsOnCard) || 0))),
        finish: body.finish === true,
      },
      learner,
    );
    return new Response(null, { status: 204 });
  } catch (err) {
    const e = ConnectError.from(err);
    if (e.code === Code.InvalidArgument) return Response.json({ error: e.rawMessage }, { status: 400 });
    return Response.json({ error: "Could not save progress." }, { status: 502 });
  }
}
