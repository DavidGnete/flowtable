import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createEventStream, type EventSourceLike, type OnlineTarget } from "./event-stream";
import { fetchEventSourceFactory, SseParser } from "./fetch-event-source";

class FakeES implements EventSourceLike {
  static all: FakeES[] = [];
  onopen: ((ev: Event) => unknown) | null = null;
  onerror: ((ev: Event) => unknown) | null = null;
  closed = false;
  private listeners = new Map<string, ((ev: MessageEvent) => unknown)[]>();
  constructor(public url: string) {
    FakeES.all.push(this);
  }
  addEventListener(type: string, l: (ev: MessageEvent) => unknown) {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), l]);
  }
  close() {
    this.closed = true;
  }
  open() {
    this.onopen?.(new Event("open"));
  }
  fail() {
    this.onerror?.(new Event("error"));
  }
  emit(type: string, data = "{}") {
    this.listeners.get(type)?.forEach((l) => l(new MessageEvent(type, { data })));
  }
}

class FakeWindow implements OnlineTarget {
  private listeners = new Map<string, Set<() => void>>();
  addEventListener(type: string, l: () => void) {
    if (!this.listeners.has(type)) this.listeners.set(type, new Set());
    this.listeners.get(type)!.add(l);
  }
  removeEventListener(type: string, l: () => void) {
    this.listeners.get(type)?.delete(l);
  }
  fire(type: string) {
    this.listeners.get(type)?.forEach((l) => l());
  }
  count() {
    let n = 0;
    this.listeners.forEach((s) => (n += s.size));
    return n;
  }
}

function setup() {
  const win = new FakeWindow();
  const stream = createEventStream("/api/stream", {
    createEventSource: (url) => new FakeES(url),
    onlineTarget: win,
    minDelayMs: 1000,
    maxDelayMs: 4000,
  });
  const onChange = vi.fn();
  const statuses: string[] = [];
  const offStatus = stream.subscribeStatus(() => statuses.push(stream.getStatus()));
  const offChange = stream.subscribeChanges(onChange);
  return { win, stream, onChange, statuses, off: () => (offStatus(), offChange()) };
}

const last = () => FakeES.all[FakeES.all.length - 1];

beforeEach(() => {
  FakeES.all = [];
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

describe("createEventStream", () => {
  it("abre una sola conexión y llama a onChange con resync y order", () => {
    const { stream, onChange } = setup();
    expect(FakeES.all).toHaveLength(1);
    expect(last().url).toBe("/api/stream");
    expect(stream.getStatus()).toBe("connecting");

    last().open();
    expect(stream.getStatus()).toBe("connected");
    last().emit("resync");
    last().emit("order", '{"orderId":"x"}');
    expect(onChange).toHaveBeenCalledTimes(2);
  });

  it("reconecta con espera creciente y vuelve a llamar a onChange", () => {
    const { stream, onChange, statuses } = setup();
    last().open();
    last().fail();
    expect(stream.getStatus()).toBe("offline");
    expect(FakeES.all[0].closed).toBe(true);

    vi.advanceTimersByTime(999);
    expect(FakeES.all).toHaveLength(1);
    vi.advanceTimersByTime(1);
    expect(FakeES.all).toHaveLength(2);

    // Falla otra vez: ahora espera 2 s, luego 4 s (tope).
    last().fail();
    vi.advanceTimersByTime(1999);
    expect(FakeES.all).toHaveLength(2);
    vi.advanceTimersByTime(1);
    expect(FakeES.all).toHaveLength(3);
    last().fail();
    vi.advanceTimersByTime(4000);
    expect(FakeES.all).toHaveLength(4);
    last().fail();
    vi.advanceTimersByTime(4000);
    expect(FakeES.all).toHaveLength(5);

    // Conecta: el servidor manda resync y se llama al callback.
    last().open();
    last().emit("resync");
    expect(stream.getStatus()).toBe("connected");
    expect(onChange).toHaveBeenCalledTimes(1);
    expect(statuses).toEqual(["connected", "offline", "connected"]);

    // Tras conectar, la espera vuelve a 1 s.
    last().fail();
    vi.advanceTimersByTime(1000);
    expect(FakeES.all).toHaveLength(6);
  });

  it("ignora eventos de una conexión vieja", () => {
    const { onChange } = setup();
    const first = last();
    first.fail();
    first.emit("order");
    first.open();
    expect(onChange).not.toHaveBeenCalled();
  });

  it("queda offline sin internet y reconecta al instante al volver", () => {
    const { win, stream } = setup();
    last().open();
    win.fire("offline");
    expect(stream.getStatus()).toBe("offline");
    expect(last().closed).toBe(true);
    expect(FakeES.all).toHaveLength(1);

    win.fire("online");
    expect(FakeES.all).toHaveLength(2);
    last().open();
    expect(stream.getStatus()).toBe("connected");

    // El reintento lento programado al quedar offline ya no abre otra.
    vi.advanceTimersByTime(10000);
    expect(FakeES.all).toHaveLength(2);
  });

  it("cierra todo cuando se va el último suscriptor", () => {
    const { win, stream, off } = setup();
    last().fail();
    off();
    expect(win.count()).toBe(0);
    vi.advanceTimersByTime(60000);
    expect(FakeES.all).toHaveLength(1);
    expect(stream.getStatus()).toBe("connecting");

    // Volver a suscribirse abre de nuevo.
    const offAgain = stream.subscribeChanges(() => {});
    expect(FakeES.all).toHaveLength(2);
    offAgain();
    expect(last().closed).toBe(true);
  });
});

describe("SseParser", () => {
  it("parsea eventos, ignora comentarios y une trozos partidos", () => {
    const p = new SseParser();
    expect(p.push("event: resync\ndata: {}\n\n: ping\n\nevent: ord")).toEqual([
      { event: "resync", data: "{}" },
    ]);
    expect(p.push('er\r\ndata: {"orderId":"a"}\r')).toEqual([]);
    expect(p.push("\n\r\n")).toEqual([{ event: "order", data: '{"orderId":"a"}' }]);
    expect(p.push("data: x\ndata: y\n\n")).toEqual([{ event: "message", data: "x\ny" }]);
  });
});

describe("fetchEventSourceFactory", () => {
  beforeEach(() => vi.useRealTimers());

  function streamResponse(chunks: string[], status = 200) {
    const enc = new TextEncoder();
    const body = new ReadableStream<Uint8Array>({
      start(c) {
        chunks.forEach((ch) => c.enqueue(enc.encode(ch)));
        c.close();
      },
    });
    return new Response(body, { status, headers: { "Content-Type": "text/event-stream" } });
  }

  it("manda los encabezados, abre, entrega eventos y avisa error al cerrar", async () => {
    const fetchImpl = vi.fn(async () =>
      streamResponse(["event: resync\ndata: {}\n\n", 'event: order\ndata: {"orderId":"1"}\n\n']),
    );
    const es = fetchEventSourceFactory({ "X-Store-Slug": "mi-local" }, fetchImpl)("/s");
    const got: string[] = [];
    const done = new Promise<void>((resolve) => {
      es.onerror = () => resolve();
    });
    es.onopen = () => got.push("open");
    es.addEventListener("resync", () => got.push("resync"));
    es.addEventListener("order", (ev) => got.push(`order:${ev.data}`));
    await done;
    expect(got).toEqual(["open", "resync", 'order:{"orderId":"1"}']);
    const init = (fetchImpl.mock.calls[0] as unknown as [string, RequestInit])[1];
    expect(init.headers).toMatchObject({ "X-Store-Slug": "mi-local", Accept: "text/event-stream" });
  });

  it("avisa error sin abrir si la respuesta no es 200", async () => {
    const es = fetchEventSourceFactory({}, async () => streamResponse([], 401))("/s");
    let opened = false;
    es.onopen = () => (opened = true);
    await new Promise<void>((resolve) => (es.onerror = () => resolve()));
    expect(opened).toBe(false);
  });

  it("close() no dispara onerror", async () => {
    const es = fetchEventSourceFactory({}, (_url, init) => {
      return new Promise<Response>((_res, rej) => {
        init?.signal?.addEventListener("abort", () => rej(new DOMException("abort", "AbortError")));
      });
    })("/s");
    const onerror = vi.fn();
    es.onerror = onerror;
    es.close();
    await new Promise((r) => setTimeout(r, 10));
    expect(onerror).not.toHaveBeenCalled();
  });
});
