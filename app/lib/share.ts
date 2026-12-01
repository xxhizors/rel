import type { ReaderCard } from "@rel/contracts/gateway/v1/screens_pb";

/**
 * The text a reader shares to their own AI app: the server's intro line, the
 * card's content (Markdown, which AI apps read well; diagrams and media as
 * their text equivalents), where it is from, and the question.
 */
export function cardShareText(opts: {
  intro: string;
  card: ReaderCard;
  deckTitle: string;
  position: number;
  total: number;
  link: string;
  question: string;
}): string {
  const parts: string[] = [];
  for (const item of opts.card.mediaItems) {
    const c = item.content;
    switch (c.case) {
      case "text":
        parts.push(c.value.markdown.trim());
        break;
      case "diagram":
        parts.push(`[Diagram: ${c.value.alt}]` + (c.value.caption ? ` ${c.value.caption}` : ""));
        break;
      case "image":
        parts.push(`[Image: ${c.value.alt}]` + (c.value.caption ? ` ${c.value.caption}` : ""));
        break;
      case "video":
        parts.push(`[Video transcript]\n${c.value.transcript}`);
        break;
      case "audio":
        parts.push(`[Audio transcript]\n${c.value.transcript}`);
        break;
      case "interactive":
        parts.push(`[Interactive: ${c.value.description}]`);
        break;
    }
  }
  return [
    opts.intro,
    "",
    "---",
    parts.filter(Boolean).join("\n\n"),
    "---",
    "",
    `From "${opts.deckTitle}", card ${opts.position} of ${opts.total}: ${opts.link}`,
    "",
    `My question: ${opts.question.trim()}`,
  ].join("\n");
}
