// EventSource sobre fetch, para poder mandar encabezados (el panel manda
// X-Store-Slug; el EventSource del navegador no permite encabezados).
// Solo implementa lo que usa event-stream.ts: onopen, onerror, eventos con
// nombre y close. No reconecta solo: de eso se encarga event-stream.ts.

import type { EventSourceFactory, EventSourceLike } from "./event-stream";

export type SseMessage = { event: string; data: string };

/** Parser incremental del formato text/event-stream (solo event y data). */
export class SseParser {
  private buffer = "";
  private event = "";
  private data: string[] = [];

  push(chunk: string): SseMessage[] {
    this.buffer += chunk;
    const out: SseMessage[] = [];
    for (;;) {
      const match = /\r\n|\n|\r/.exec(this.buffer);
      if (!match) break;
      // Un \r al final del bloque puede ser la mitad de \r\n: espera más.
      if (match[0] === "\r" && match.index === this.buffer.length - 1) break;
      const line = this.buffer.slice(0, match.index);
      this.buffer = this.buffer.slice(match.index + match[0].length);
      this.line(line, out);
    }
    return out;
  }

  private line(line: string, out: SseMessage[]) {
    if (line === "") {
      if (this.data.length > 0) {
        out.push({ event: this.event || "message", data: this.data.join("\n") });
      }
      this.event = "";
      this.data = [];
      return;
    }
    if (line.startsWith(":")) return; // comentario (": ping")
    const colon = line.indexOf(":");
    const field = colon === -1 ? line : line.slice(0, colon);
    let value = colon === -1 ? "" : line.slice(colon + 1);
    if (value.startsWith(" ")) value = value.slice(1);
    if (field === "event") this.event = value;
    else if (field === "data") this.data.push(value);
  }
}

type Listener = (ev: MessageEvent) => unknown;

class FetchEventSource implements EventSourceLike {
  onopen: ((ev: Event) => unknown) | null = null;
  onerror: ((ev: Event) => unknown) | null = null;
  private listeners = new Map<string, Set<Listener>>();
  private controller = new AbortController();
  private closed = false;

  constructor(
    url: string,
    headers: Record<string, string>,
    fetchImpl: typeof fetch,
  ) {
    void this.run(url, headers, fetchImpl);
  }

  addEventListener(type: string, listener: Listener): void {
    let set = this.listeners.get(type);
    if (!set) {
      set = new Set();
      this.listeners.set(type, set);
    }
    set.add(listener);
  }

  close(): void {
    this.closed = true;
    this.controller.abort();
  }

  private fail() {
    if (this.closed) return;
    this.closed = true;
    this.onerror?.(new Event("error"));
  }

  private async run(url: string, headers: Record<string, string>, fetchImpl: typeof fetch) {
    try {
      const res = await fetchImpl(url, {
        headers: { Accept: "text/event-stream", ...headers },
        cache: "no-store",
        signal: this.controller.signal,
      });
      if (!res.ok || !res.body) {
        this.fail();
        return;
      }
      if (this.closed) return;
      this.onopen?.(new Event("open"));
      const reader = res.body.getReader();
      const decoder = new TextDecoder();
      const parser = new SseParser();
      for (;;) {
        const { done, value } = await reader.read();
        if (done || this.closed) break;
        for (const msg of parser.push(decoder.decode(value, { stream: true }))) {
          if (this.closed) return;
          const ev = new MessageEvent(msg.event, { data: msg.data });
          this.listeners.get(msg.event)?.forEach((l) => l(ev));
        }
      }
      this.fail(); // el servidor cerró: se reconecta desde event-stream.ts
    } catch {
      this.fail(); // red caída o close() (en ese caso fail no hace nada)
    }
  }
}

/** Fábrica para createEventStream que manda estos encabezados. */
export function fetchEventSourceFactory(
  headers: Record<string, string>,
  fetchImpl: typeof fetch = (...args) => fetch(...args),
): EventSourceFactory {
  return (url) => new FetchEventSource(url, headers, fetchImpl);
}
