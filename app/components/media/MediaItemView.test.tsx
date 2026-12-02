import { create } from "@bufbuild/protobuf";
import { MediaItemSchema } from "@rel/contracts/knowledge/v1/knowledge_pb";
import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { MediaItemView } from "./MediaItemView";

vi.mock("mermaid", () => ({
  default: { initialize: vi.fn(), render: vi.fn(async () => ({ svg: "<svg data-testid='diagram'></svg>" })) },
}));

const item = (content: Parameters<typeof create<typeof MediaItemSchema>>[1]) => create(MediaItemSchema, { id: "m", ...content });

describe("MediaItemView", () => {
  it("image: drawn from its asset URL with alt text and caption", () => {
    render(<MediaItemView item={item({ content: { case: "image", value: { assetId: "a1", alt: "A ring of nodes", caption: "Figure 1" } } })} assetUrls={{ a1: "https://cdn/x.png" }} />);
    expect(screen.getByRole("img", { name: "A ring of nodes" }).getAttribute("src")).toBe("https://cdn/x.png");
    expect(screen.getByText("Figure 1")).toBeTruthy();
  });

  it("image: shows who made it after the caption", () => {
    render(<MediaItemView item={item({ content: { case: "image", value: { assetId: "a1", alt: "Portrait", caption: "Bernhard Riemann", credit: "Wikimedia Commons, public domain" } } })} assetUrls={{ a1: "https://cdn/x.png" }} />);
    expect(screen.getByRole("figure").querySelector("figcaption")?.textContent).toBe("Bernhard RiemannWikimedia Commons, public domain");
  });

  it("image without a URL shows its text equivalent", () => {
    render(<MediaItemView item={item({ content: { case: "image", value: { assetId: "a1", alt: "A ring of nodes" } } })} assetUrls={{}} />);
    expect(screen.getByText("A ring of nodes")).toBeTruthy();
    expect(screen.queryByRole("img")).toBeNull();
  });

  it("video: controls, poster and an expandable transcript", () => {
    const { container } = render(
      <MediaItemView
        item={item({ content: { case: "video", value: { assetId: "v", posterAssetId: "p", transcript: "Hello there" } } })}
        assetUrls={{ v: "https://cdn/v.mp4", p: "https://cdn/p.jpg" }}
      />,
    );
    const video = container.querySelector("video")!;
    expect(video.hasAttribute("controls")).toBe(true);
    expect(video.getAttribute("poster")).toBe("https://cdn/p.jpg");
    expect(container.querySelector("details")?.textContent).toContain("Hello there");
  });

  it("interactive: sandboxed, described", () => {
    const { container } = render(
      <MediaItemView item={item({ content: { case: "interactive", value: { assetId: "i", description: "Try a quorum" } } })} assetUrls={{ i: "https://cdn/i.html" }} />,
    );
    expect(container.querySelector("iframe")?.getAttribute("sandbox")).toBe("allow-scripts");
    expect(screen.getAllByText("Try a quorum").length).toBeGreaterThan(0);
  });

  it("diagram: drawn by Mermaid with its alt text as the label", async () => {
    render(<MediaItemView item={item({ content: { case: "diagram", value: { syntax: 1, source: "graph LR; A-->B", alt: "A leads to B" } } })} assetUrls={{}} />);
    expect(await screen.findByRole("img", { name: "A leads to B" })).toBeTruthy();
  });

  it("an unknown media type asks for a newer app instead of failing", () => {
    render(<MediaItemView item={item({})} assetUrls={{}} />);
    expect(screen.getByText("This content needs a newer version of the app.")).toBeTruthy();
  });
});
