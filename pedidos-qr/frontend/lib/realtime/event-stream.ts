// Conexión SSE con reconexión propia (contracts.md, sección 3 "Tiempo real").
//
// Uso normal: el hook `useEventStream` de ./use-event-stream.ts. Este archivo
// es la parte sin React, para poder probarla en Node.
//
// Por qué no basta el EventSource del navegador: si la respuesta no es 200
// (la API caída detrás del proxy de Next da 500/502, un token inválido da 404)
// el EventSource se cierra para siempre. Aquí se cierra y se vuelve a abrir
// con espera creciente (1 s, 2 s, 4 s… hasta 15 s), y de inmediato cuando el
// navegador avisa que volvió internet.

export type StreamStatus = "connected" | "connecting" | "offline";

/** Lo mínimo de EventSource que se usa; permite simularlo en pruebas. */
export interface EventSourceLike {
  onopen: ((ev: Event) => unknown) | null;
  onerror: ((ev: Event) => unknown) | null;
  addEventListener(type: string, listener: (ev: MessageEvent) => unknown): void;
  close(): void;
}

export type EventSourceFactory = (url: string) => EventSourceLike;

/** Lo mínimo de window para escuchar online/offline. */
export interface OnlineTarget {
  addEventListener(type: "online" | "offline", listener: () => void): void;
  removeEventListener(type: "online" | "offline", listener: () => void): void;
}

export type EventStreamOptions = {
  createEventSource?: EventSourceFactory;
  onlineTarget?: OnlineTarget | null;
  /** Espera inicial antes de reintentar, en ms. */
  minDelayMs?: number;
  /** Espera máxima entre reintentos, en ms. */
  maxDelayMs?: number;
};

export type EventStream = {
  /** Estado actual. "connecting" solo antes de la primera conexión. */
  getStatus(): StreamStatus;
  /** Avisa cuando cambia el estado. Abre la conexión si es el primero. */
  subscribeStatus(listener: () => void): () => void;
  /**
   * Avisa con cada `order` o `resync` (el servidor manda `resync` al abrir
   * cada conexión, así que también llega tras reconectar). Abre la conexión
   * si es el primero.
   */
  subscribeChanges(listener: () => void): () => void;
};

const defaultFactory: EventSourceFactory = (url) => new EventSource(url);

/**
 * Crea el almacén de una URL de stream. No abre nada hasta que alguien se
 * suscribe, y cierra todo cuando se va el último suscriptor.
 */
export function createEventStream(url: string, options: EventStreamOptions = {}): EventStream {
  const createES = options.createEventSource ?? defaultFactory;
  const onlineTarget =
    options.onlineTarget !== undefined
      ? options.onlineTarget
      : typeof window !== "undefined"
        ? window
        : null;
  const minDelay = options.minDelayMs ?? 1000;
  const maxDelay = options.maxDelayMs ?? 15000;

  const statusListeners = new Set<() => void>();
  const changeListeners = new Set<() => void>();
  let status: StreamStatus = "connecting";
  let es: EventSourceLike | null = null;
  let timer: ReturnType<typeof setTimeout> | null = null;
  let delay = minDelay;
  let active = false;

  function setStatus(next: StreamStatus) {
    if (status === next) return;
    status = next;
    statusListeners.forEach((l) => l());
  }

  function notifyChange() {
    changeListeners.forEach((l) => l());
  }

  function clearTimer() {
    if (timer !== null) {
      clearTimeout(timer);
      timer = null;
    }
  }

  function closeES() {
    if (es) {
      es.onopen = null;
      es.onerror = null;
      es.close();
      es = null;
    }
  }

  function connect() {
    clearTimer();
    closeES();
    if (!active) return;
    const source = createES(url);
    es = source;
    source.onopen = () => {
      if (es !== source) return;
      delay = minDelay;
      setStatus("connected");
    };
    source.onerror = () => {
      if (es !== source) return;
      // Se cierra y se reintenta por cuenta propia (ver arriba).
      closeES();
      setStatus("offline");
      scheduleReconnect();
    };
    source.addEventListener("resync", () => {
      if (es === source) notifyChange();
    });
    source.addEventListener("order", () => {
      if (es === source) notifyChange();
    });
  }

  function scheduleReconnect() {
    clearTimer();
    if (!active) return;
    const wait = delay;
    delay = Math.min(delay * 2, maxDelay);
    timer = setTimeout(() => {
      timer = null;
      connect();
    }, wait);
  }

  const handleOnline = () => {
    if (!active) return;
    delay = minDelay;
    if (status !== "connected") connect();
  };
  const handleOffline = () => {
    if (!active) return;
    closeES();
    clearTimer();
    setStatus("offline");
    // Sin internet no tiene sentido reintentar: se espera el evento "online".
    // Por si ese evento nunca llega, se deja un reintento lento.
    delay = maxDelay;
    scheduleReconnect();
  };

  function start() {
    if (active) return;
    active = true;
    delay = minDelay;
    onlineTarget?.addEventListener("online", handleOnline);
    onlineTarget?.addEventListener("offline", handleOffline);
    connect();
  }

  function stop() {
    if (!active) return;
    active = false;
    onlineTarget?.removeEventListener("online", handleOnline);
    onlineTarget?.removeEventListener("offline", handleOffline);
    clearTimer();
    closeES();
    // Una suscripción nueva vuelve a empezar como la primera vez.
    status = "connecting";
  }

  function maybeStop() {
    if (statusListeners.size === 0 && changeListeners.size === 0) stop();
  }

  function track(set: Set<() => void>, listener: () => void): () => void {
    // Envuelve para que el mismo listener suscrito dos veces cuente dos veces.
    const entry = () => listener();
    set.add(entry);
    start();
    return () => {
      set.delete(entry);
      maybeStop();
    };
  }

  return {
    getStatus: () => status,
    subscribeStatus: (listener) => track(statusListeners, listener),
    subscribeChanges: (listener) => track(changeListeners, listener),
  };
}
