"use client";

import { clipAtOrAfter, listenLeftMs, listenTime, nextClip } from "@rel/core";
import type { ReaderCard } from "@rel/contracts/gateway/v1/screens_pb";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

const SKIP_SEC = 15;
/** Back within this much of a clip's start goes to the card before. */
const RESTART_SEC = 3;

type Saved = { card: number; ms: number };

/**
 * Listen to a deck: each card's narration plays in order, and the reader turns
 * the page with it, so looking back at the phone shows the card being heard.
 * Turning the page by hand moves the listening along. The lock screen and
 * earphones work through the Media Session API (play, pause, next, back).
 * Where listening stopped is remembered per deck on this device.
 */
export function ListenBar({
  deckId,
  deckTitle,
  cards,
  assetUrls,
  index,
  onTurn,
}: {
  deckId: string;
  deckTitle: string;
  cards: ReaderCard[];
  assetUrls: Record<string, string>;
  index: number;
  onTurn: (to: number) => void;
}) {
  const clipMs = useMemo(
    () => cards.map((c) => (c.audioAssetId && assetUrls[c.audioAssetId] ? Number(c.audioDurationMs) : 0)),
    [cards, assetUrls],
  );
  const audio = useRef<HTMLAudioElement>(null);
  const loaded = useRef(-1);
  const [on, setOn] = useState(false);
  const [playing, setPlaying] = useState(false);
  const [positionMs, setPositionMs] = useState(0);
  const key = `rel.listen:${deckId}`;

  const save = useCallback(
    (s: Saved | null) => {
      try {
        if (s) localStorage.setItem(key, JSON.stringify(s));
        else localStorage.removeItem(key);
      } catch {
        // Private windows may refuse storage; listening still works.
      }
    },
    [key],
  );

  /** Puts card i's clip in the player, startMs in, and plays it if asked. */
  const load = useCallback(
    (i: number, play: boolean, startMs = 0) => {
      const a = audio.current;
      const c = cards[i];
      if (!a || !c) return;
      loaded.current = i;
      a.src = assetUrls[c.audioAssetId];
      if (startMs > 0) a.addEventListener("loadedmetadata", () => (a.currentTime = startMs / 1000), { once: true });
      setPositionMs(startMs);
      if ("mediaSession" in navigator) {
        navigator.mediaSession.metadata = new MediaMetadata({ title: deckTitle, artist: `Card ${i + 1} of ${cards.length}`, album: "REL" });
      }
      if (play) a.play().catch(() => setPlaying(false));
    },
    [cards, assetUrls, deckTitle],
  );

  /** Plays from card i, or from the next card that has a clip. */
  const playFrom = useCallback(
    (i: number, startMs = 0) => {
      const at = clipAtOrAfter(clipMs, i);
      if (at < 0) return;
      if (at !== index) onTurn(at);
      load(at, true, at === i ? startMs : 0);
    },
    [clipMs, index, load, onTurn],
  );

  function start() {
    let saved: Saved | null = null;
    try {
      saved = JSON.parse(localStorage.getItem(key) ?? "null");
    } catch {}
    setOn(true);
    playFrom(index, saved?.card === index ? saved.ms : 0);
  }

  function stop() {
    audio.current?.pause();
    setOn(false);
    if ("mediaSession" in navigator) navigator.mediaSession.metadata = null;
  }

  const skip = useCallback(
    (by: 1 | -1) => {
      const a = audio.current;
      if (!a) return;
      if (by === -1 && a.currentTime > RESTART_SEC) {
        a.currentTime = 0;
        return;
      }
      let to = -1;
      if (by === 1) to = nextClip(clipMs, loaded.current);
      else for (let i = loaded.current - 1; i >= 0 && to < 0; i--) if (clipMs[i] > 0) to = i;
      if (to < 0) {
        a.currentTime = 0;
        return;
      }
      onTurn(to);
      load(to, !a.paused);
    },
    [clipMs, load, onTurn],
  );

  const seek = useCallback((sec: number) => {
    const a = audio.current;
    if (a) a.currentTime = Math.max(0, Math.min(a.currentTime + sec, a.duration || Infinity));
  }, []);

  // The reader turned the page by hand while listening: listen to that card.
  useEffect(() => {
    if (!on || index === loaded.current) return;
    if (clipMs[index] > 0) load(index, !audio.current?.paused);
    else audio.current?.pause();
  }, [index, on, clipMs, load]);

  // Lock screen and earphone controls.
  useEffect(() => {
    if (!on || !("mediaSession" in navigator)) return;
    const ms = navigator.mediaSession;
    const handlers: [MediaSessionAction, MediaSessionActionHandler][] = [
      ["play", () => audio.current?.play()],
      ["pause", () => audio.current?.pause()],
      ["nexttrack", () => skip(1)],
      ["previoustrack", () => skip(-1)],
      ["seekforward", () => seek(SKIP_SEC)],
      ["seekbackward", () => seek(-SKIP_SEC)],
      ["stop", () => stop()],
    ];
    for (const [action, handler] of handlers) {
      try {
        ms.setActionHandler(action, handler);
      } catch {
        // Not every browser supports every action.
      }
    }
    return () => {
      for (const [action] of handlers) {
        try {
          ms.setActionHandler(action, null);
        } catch {}
      }
    };
  }, [on, skip, seek]);

  // Leaving the deck stops listening.
  useEffect(() => () => audio.current?.pause(), []);

  if (clipMs.every((ms) => ms === 0)) return null;

  const total = listenLeftMs(clipMs, 0);
  const left = listenLeftMs(clipMs, Math.max(loaded.current, 0), positionMs);
  const done = total - left;

  return (
    <div className="pointer-events-none fixed inset-x-0 bottom-0 z-20 px-4 pb-[max(1rem,env(safe-area-inset-bottom))]">
      <audio
        ref={audio}
        preload="none"
        onPlay={() => setPlaying(true)}
        onPause={(e) => {
          setPlaying(false);
          // A clip that ended is not a place to resume from.
          if (loaded.current >= 0 && !e.currentTarget.ended) save({ card: loaded.current, ms: positionMs });
        }}
        onTimeUpdate={(e) => setPositionMs(Math.round(e.currentTarget.currentTime * 1000))}
        onEnded={() => {
          // Chosen here, not in an effect: with the phone locked the next clip
          // must start in the same event, or the browser may not allow it.
          const next = nextClip(clipMs, loaded.current);
          if (next < 0) {
            save(null);
            setPlaying(false);
            return;
          }
          load(next, true);
          onTurn(next);
        }}
      />
      {on ? (
        <div className="pointer-events-auto mx-auto max-w-[38rem] overflow-hidden rounded-2xl border border-line bg-sheet shadow-[0_6px_24px_-8px_rgb(0_0_0/0.25)]">
          <div className="h-0.5 bg-line" aria-hidden="true">
            <div className="h-full bg-signal transition-[width] duration-500" style={{ width: `${total ? (done / total) * 100 : 0}%` }} />
          </div>
          <div className="flex items-center gap-1 px-2 py-1.5">
            <IconButton label="Previous card" onClick={() => skip(-1)}>
              <path d="M6 5h2v14H6zM20 5v14L9 12z" />
            </IconButton>
            <IconButton label={playing ? "Pause" : "Play"} onClick={() => (playing ? audio.current?.pause() : audio.current?.play())} big>
              {playing ? <path d="M7 5h4v14H7zM13 5h4v14h-4z" /> : <path d="M8 5v14l11-7z" />}
            </IconButton>
            <IconButton label="Next card" onClick={() => skip(1)}>
              <path d="M16 5h2v14h-2zM4 5v14l11-7z" />
            </IconButton>
            <p className="min-w-0 flex-1 truncate px-2 text-[0.85rem] text-muted tabular-nums" aria-live="polite">
              {Math.max(loaded.current, 0) + 1} of {cards.length} · {listenTime(left)} left
            </p>
            <IconButton label="Stop listening" onClick={stop}>
              <path d="M6.4 5 5 6.4 10.6 12 5 17.6 6.4 19 12 13.4 17.6 19 19 17.6 13.4 12 19 6.4 17.6 5 12 10.6z" />
            </IconButton>
          </div>
        </div>
      ) : (
        <div className="mx-auto flex max-w-[38rem] justify-end">
          <button
            type="button"
            onClick={start}
            className="pointer-events-auto inline-flex h-11 items-center gap-2 rounded-full border border-line bg-sheet pr-4 pl-3 text-[0.9rem] font-medium shadow-[0_6px_24px_-8px_rgb(0_0_0/0.25)] hover:text-signal focus-visible:outline-2 focus-visible:outline-signal"
          >
            <svg viewBox="0 0 24 24" className="size-5 fill-current" aria-hidden="true">
              <path d="M12 3a9 9 0 0 0-9 9v6a3 3 0 0 0 3 3h1v-8H5v-1a7 7 0 0 1 14 0v1h-2v8h1a3 3 0 0 0 3-3v-6a9 9 0 0 0-9-9z" />
            </svg>
            Listen <span className="text-muted tabular-nums">{listenTime(listenLeftMs(clipMs, index))}</span>
          </button>
        </div>
      )}
    </div>
  );
}

function IconButton({ label, onClick, big, children }: { label: string; onClick: () => void; big?: boolean; children: React.ReactNode }) {
  return (
    <button
      type="button"
      aria-label={label}
      onClick={onClick}
      className={`inline-flex size-11 shrink-0 items-center justify-center rounded-full hover:text-signal focus-visible:outline-2 focus-visible:outline-signal ${big ? "bg-signal text-on-signal hover:text-on-signal" : ""}`}
    >
      <svg viewBox="0 0 24 24" className={`${big ? "size-6" : "size-5"} fill-current`} aria-hidden="true">
        {children}
      </svg>
    </button>
  );
}
