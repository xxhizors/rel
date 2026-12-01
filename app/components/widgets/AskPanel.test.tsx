import { create } from "@bufbuild/protobuf";
import { AskConfigSchema, ReaderCardSchema } from "@rel/contracts/gateway/v1/screens_pb";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AskPanel } from "./AskPanel";

const config = create(AskConfigSchema, {
  label: "Ask about this card", placeholder: "What is unclear?", shareLabel: "Ask in my AI app",
  shareIntro: "I'm learning with REL.", thanks: "Your question is saved.", maxLength: 500,
});
const card = create(ReaderCardSchema, {
  cardId: "c1", version: 2, mediaItems: [{ id: "t", content: { case: "text", value: { markdown: "## Why keys?" } } }],
});

function setup() {
  render(<AskPanel config={config} card={card} deckId="d1" deckTitle="React" trackId="t1" position={3} total={7} />);
}

async function askQuestion(text: string) {
  await userEvent.click(screen.getByRole("button", { name: "Ask about this card" }));
  await userEvent.type(screen.getByRole("textbox", { name: "Ask about this card" }), text);
  await userEvent.click(screen.getByRole("button", { name: "Ask in my AI app" }));
}

describe("AskPanel", () => {
  let fetchMock: ReturnType<typeof vi.fn>;
  beforeEach(() => {
    fetchMock = vi.fn(async () => new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", fetchMock);
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    Reflect.deleteProperty(navigator, "share");
  });

  it("records the question and opens the share sheet with the card and the question", async () => {
    const share = vi.fn(async () => {});
    Object.defineProperty(navigator, "share", { value: share, configurable: true });
    setup();
    await askQuestion("Why not the index?");

    expect(fetchMock).toHaveBeenCalledOnce();
    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toBe("/api/questions");
    expect(JSON.parse(init.body)).toEqual({ cardId: "c1", cardVersion: 2, deckId: "d1", trackId: "t1", question: "Why not the index?" });

    const shared = (share.mock.calls[0] as unknown as [ShareData])[0].text!;
    expect(shared).toContain("## Why keys?");
    expect(shared).toContain('From "React", card 3 of 7');
    expect(shared.endsWith("My question: Why not the index?")).toBe(true);
    const status = (await screen.findByRole("status")).textContent!;
    expect(status).toContain("Your question is saved.");
    expect(status).not.toContain("Copied");
  });

  it("copies the text where sharing is not available", async () => {
    const writeText = vi.fn(async () => {});
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    setup();
    await askQuestion("Why?");
    expect(writeText).toHaveBeenCalledOnce();
    expect((await screen.findByRole("status")).textContent).toContain("Copied. Paste it into your AI app.");
  });

  it("closing the share sheet is not an error", async () => {
    Object.defineProperty(navigator, "share", { value: vi.fn(async () => { throw new DOMException("closed", "AbortError"); }), configurable: true });
    setup();
    await askQuestion("Why?");
    const status = (await screen.findByRole("status")).textContent!;
    expect(status).toContain("Your question is saved.");
    expect(status).not.toContain("Could not");
  });

  it("a failed save never blocks the reader", async () => {
    fetchMock.mockRejectedValueOnce(new Error("offline"));
    const share = vi.fn(async () => {});
    Object.defineProperty(navigator, "share", { value: share, configurable: true });
    setup();
    await askQuestion("Why?");
    await waitFor(() => expect(share).toHaveBeenCalledOnce());
  });

  it("does not send an empty question", async () => {
    setup();
    await userEvent.click(screen.getByRole("button", { name: "Ask about this card" }));
    expect((screen.getByRole("button", { name: "Ask in my AI app" }) as HTMLButtonElement).disabled).toBe(true);
    expect(fetchMock).not.toHaveBeenCalled();
  });
});
