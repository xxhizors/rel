import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Markdown } from "./Markdown";

const html = (src: string) => render(<Markdown source={src} />).container.innerHTML;

describe("Markdown allowlist (same as the backend)", () => {
  it("renders the allowed elements", () => {
    const out = html("## Why\n\n### Detail\n\n*a* **b** `c`\n\n- one\n  - two\n\n> quote\n\n```\ncode\n```\n\n[docs](https://example.com)");
    for (const tag of ["<h2>", "<h3>", "<em>", "<strong>", "<code>", "<ul>", "<blockquote>", "<pre>"]) {
      expect(out).toContain(tag);
    }
    expect(out).toContain('<a href="https://example.com" target="_blank" rel="noopener noreferrer">docs</a>');
  });

  it("never renders raw HTML", () => {
    const out = html('a <b>bold</b> <script>alert(1)</script>\n\n<div onclick="x()">block</div>');
    expect(out).not.toContain("<b>");
    expect(out).not.toContain("<script");
    expect(out).not.toContain("onclick");
  });

  it("does not render images (they are image media items)", () => {
    expect(html("![alt](https://example.com/x.png)")).not.toContain("<img");
  });

  it("unwraps headings outside ##/### to their text", () => {
    const out = html("# Title\n\n#### Deep");
    expect(out).not.toMatch(/<h1|<h4/);
    expect(out).toContain("Title");
  });

  it("drops links that are not http(s)", () => {
    const out = html("[x](javascript:alert(1)) [y](/relative)");
    expect(out).not.toContain("<a");
    expect(out).toContain("x");
  });
});
