"use client";

// Hook de tiempo real para la caja y el seguimiento (contracts.md, sección 3).
//
//   import { useEventStream, type StreamStatus } from "@/lib/realtime/use-event-stream";
//
//   // Seguimiento del cliente:
//   const status = useEventStream(`/api/public/orders/${trackingToken}/stream`, refetch);
//   // Caja (el panel identifica el local con X-Store-Slug):
//   const status = useEventStream("/api/panel/orders/stream", refetch, {
//     headers: { "X-Store-Slug": slug },
//   });
//
// useEventStream(url: string | null, onChange: () => void,
//                options?: { headers?: Record<string, string> }): StreamStatus
//
// - `url`: ruta del stream. Con `null` no se conecta (estado "connecting").
// - `onChange()`: se llama con cada evento `order` y con cada `resync`. El
//   servidor manda `resync` al abrir cada conexión, así que también se llama al
//   conectar la primera vez y tras cada reconexión. No recibe datos a
//   propósito: el cliente no confía en el evento y vuelve a pedir
//   `GET /panel/orders` o el seguimiento. Puede cambiar en cada render (no
//   reabre la conexión).
// - `headers`: si vienen, usa fetch en vez de EventSource (EventSource no
//   permite encabezados). Cambiar su contenido reabre la conexión; un objeto
//   nuevo con el mismo contenido, no.
// - Devuelve StreamStatus = "connecting" | "connected" | "offline":
//   "connecting" antes de la primera conexión, "connected" con el stream
//   abierto, "offline" si se cayó (sigue reintentando con espera de 1 s a
//   15 s, y al instante cuando vuelve internet). Muestra el aviso
//   "Sin conexión" solo con "offline". En el servidor siempre es "connecting".

import { useEffect, useEffectEvent, useMemo, useSyncExternalStore } from "react";

import { createEventStream, type EventStream, type StreamStatus } from "./event-stream";
import { fetchEventSourceFactory } from "./fetch-event-source";

export type { StreamStatus } from "./event-stream";

export type UseEventStreamOptions = { headers?: Record<string, string> };

const idle: EventStream = {
  getStatus: () => "connecting",
  subscribeStatus: () => () => {},
  subscribeChanges: () => () => {},
};

function serverStatus(): StreamStatus {
  return "connecting";
}

export function useEventStream(
  url: string | null,
  onChange: () => void,
  options?: UseEventStreamOptions,
): StreamStatus {
  // Clave estable para no reabrir la conexión con cada objeto nuevo.
  const headersKey = options?.headers ? JSON.stringify(options.headers) : "";
  const stream = useMemo(() => {
    if (!url) return idle;
    if (!headersKey) return createEventStream(url);
    const headers = JSON.parse(headersKey) as Record<string, string>;
    return createEventStream(url, { createEventSource: fetchEventSourceFactory(headers) });
  }, [url, headersKey]);
  const status = useSyncExternalStore(stream.subscribeStatus, stream.getStatus, serverStatus);
  const handleChange = useEffectEvent(onChange);
  useEffect(() => stream.subscribeChanges(() => handleChange()), [stream]);
  return status;
}
