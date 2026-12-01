import ReactMarkdown, { type Components } from "react-markdown";

/**
 * The same allowlist as the backend (knowledge/domain/markdown.go): ##/###
 * headings, paragraphs, emphasis, inline and fenced code, lists, blockquotes
 * and http(s) links. Raw HTML is dropped; anything else (images, #/####
 * headings, rules) is unwrapped to its text.
 */
export const ALLOWED_ELEMENTS = [
  "p", "br", "h2", "h3", "em", "strong", "code", "pre",
  "ul", "ol", "li", "blockquote", "a",
];

const components: Components = {
  a({ href, children }) {
    if (!href || !/^https?:\/\//i.test(href)) return <>{children}</>;
    return (
      <a href={href} target="_blank" rel="noopener noreferrer">
        {children}
      </a>
    );
  },
};

export function Markdown({ source }: { source: string }) {
  return (
    <div className="prose-card">
      <ReactMarkdown allowedElements={ALLOWED_ELEMENTS} unwrapDisallowed skipHtml components={components}>
        {source}
      </ReactMarkdown>
    </div>
  );
}
