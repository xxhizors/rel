import type { MediaItem } from "@rel/contracts/knowledge/v1/knowledge_pb";
import type { ReactNode } from "react";
import { DiagramItem } from "./DiagramItem";
import { Markdown } from "./Markdown";

function Transcript({ text }: { text: string }) {
  if (!text) return null;
  return (
    <details className="mt-2 text-[0.95rem]">
      <summary className="inline-flex min-h-11 cursor-pointer items-center font-semibold text-signal">Transcript</summary>
      <p className="font-serif leading-relaxed whitespace-pre-line">{text}</p>
    </details>
  );
}

function Missing({ text }: { text: string }) {
  return (
    <div className="rounded-lg border border-dashed border-line p-4 text-[0.95rem] text-muted">
      {text || "This media is not available."}
    </div>
  );
}

/** The caption, then who made the file and its licence, in small print. */
function Caption({ children, credit }: { children?: ReactNode; credit?: string }) {
  if (!children && !credit) return null;
  return (
    <figcaption className="mt-2 text-[0.9rem] text-muted">
      {children}
      {credit && <span className={`text-[0.8rem] ${children ? "ml-1.5" : ""}`}>{credit}</span>}
    </figcaption>
  );
}

/** One media item, drawn by its template. */
export function MediaItemView({ item, assetUrls }: { item: MediaItem; assetUrls: Record<string, string> }) {
  const { content } = item;
  switch (content.case) {
    case "text":
      return <Markdown source={content.value.markdown} />;
    case "image": {
      const c = content.value;
      const url = assetUrls[c.assetId];
      return (
        <figure>
          {url ? (
            // Capped so a tall picture leaves room for the rest of the card.
            // eslint-disable-next-line @next/next/no-img-element -- presigned URL, unknown size
            <img src={url} alt={c.alt} loading="lazy" decoding="async" className="mx-auto max-h-[36vh] w-auto max-w-full rounded-lg object-contain" />
          ) : (
            <Missing text={c.alt} />
          )}
          <Caption credit={c.credit}>{c.caption}</Caption>
        </figure>
      );
    }
    case "video": {
      const c = content.value;
      const url = assetUrls[c.assetId];
      const poster = c.posterAssetId ? assetUrls[c.posterAssetId] : undefined;
      return (
        <figure>
          {url ? (
            <video controls preload="metadata" poster={poster} src={url} className="w-full rounded-lg bg-black" />
          ) : (
            <Missing text={c.caption} />
          )}
          <Caption credit={c.credit}>{c.caption}</Caption>
          <Transcript text={c.transcript} />
        </figure>
      );
    }
    case "audio": {
      const c = content.value;
      const url = assetUrls[c.assetId];
      return (
        <figure>
          {url ? <audio controls preload="metadata" src={url} className="w-full" /> : <Missing text="" />}
          <Caption credit={c.credit} />
          <Transcript text={c.transcript} />
        </figure>
      );
    }
    case "interactive": {
      const c = content.value;
      const url = assetUrls[c.assetId];
      return (
        <figure>
          <p className="mb-2 text-[0.95rem] text-muted">{c.description}</p>
          {url ? (
            <iframe src={url} title={c.description} sandbox="allow-scripts" className="aspect-[4/3] w-full rounded-lg border border-line" />
          ) : (
            <Missing text="" />
          )}
        </figure>
      );
    }
    case "diagram":
      return <DiagramItem diagram={content.value} />;
    default:
      return <p className="text-[0.95rem] text-muted">This content needs a newer version of the app.</p>;
  }
}
