"use client";

import Link from "next/link";
import { useRef, useState, useSyncExternalStore } from "react";

import { formatCOP } from "@/lib/money";
import { fetchTracking } from "@/lib/orders/api";
import { minutesLeft, minutesLeftText, statusText } from "@/lib/orders/status";
import type { Tracking } from "@/lib/orders/types";
import { useEventStream } from "@/lib/realtime/use-event-stream";
import { useOnline } from "@/lib/use-online";

type Props = { trackingToken: string; initial: Tracking };

// Reloj que avanza cada 15 s, para los minutos que faltan para pagar. En el
// servidor no hay reloj (null): así no hay diferencias al hidratar.
const TICK = 15_000;
function subscribeClock(onTick: () => void) {
  const id = window.setInterval(onTick, TICK);
  return () => window.clearInterval(id);
}
const clockNow = () => Math.floor(Date.now() / TICK) * TICK;
const serverClock = () => null;

export function TrackingView({ trackingToken, initial }: Props) {
  const [order, setOrder] = useState(initial);
  const online = useOnline();
  const now = useSyncExternalStore(subscribeClock, clockNow, serverClock);
  const seq = useRef(0);

  // El evento no trae datos en los que confiar: con cada `order`, `resync` o
  // reconexión se vuelve a pedir el seguimiento completo.
  async function refresh() {
    const mine = ++seq.current;
    const r = await fetchTracking(trackingToken);
    if (r.kind === "ok" && mine === seq.current) setOrder(r.tracking);
  }
  const stream = useEventStream(
    `/api/public/orders/${encodeURIComponent(trackingToken)}/stream`,
    () => void refresh(),
  );
  const offline = !online || stream === "offline";

  const showLabel = order.point.showLabel && order.point.label;
  const awaiting = order.status === "awaiting_payment";

  return (
    <main className="mx-auto flex max-w-md flex-col gap-6 px-4 pt-6 pb-10">
      {offline && (
        <p
          role="status"
          className="sticky top-0 z-30 -mx-4 bg-t-text px-4 py-2 text-center text-sm font-semibold text-t-background"
        >
          Sin conexión. El estado de tu pedido puede no estar al día.
        </p>
      )}

      <header className="text-center">
        <p className="font-semibold text-t-muted">{order.store.name}</p>
        {showLabel && <p className="text-t-muted">{order.point.label}</p>}
        <p className="mt-4 text-sm text-t-muted">Tu pedido</p>
        <p className="font-t-title text-7xl leading-none font-bold tabular-nums">
          {order.number}
        </p>
        {order.customerName && <p className="mt-2 text-t-muted">A nombre de {order.customerName}</p>}
      </header>

      <section
        aria-live="polite"
        className="rounded-t border border-t-border bg-t-surface p-4 text-center"
      >
        <h1 className="font-t-title text-2xl leading-snug font-bold">{statusText(order)}</h1>
        {awaiting && (
          <div className="mt-3 flex flex-col gap-1">
            <p className="text-lg">
              Total a pagar:{" "}
              <strong className="tabular-nums">{formatCOP(order.totalCents)}</strong>
            </p>
            {now !== null && (
              <p className="text-t-muted">{minutesLeftText(minutesLeft(order.expiresAt, now))}</p>
            )}
          </div>
        )}
      </section>

      <section aria-labelledby="items-h" className="flex flex-col gap-2">
        <h2 id="items-h" className="font-t-title text-lg font-bold">
          Detalle
        </h2>
        <ul>
          {order.items.map((it, i) => (
            <li key={i} className="flex justify-between gap-3 border-b border-t-border py-3">
              <div>
                <p className="font-semibold">
                  {it.quantity} × {it.name}
                </p>
                {it.modifiers.length > 0 && (
                  <p className="text-sm text-t-muted">{it.modifiers.join(", ")}</p>
                )}
                {it.notes && <p className="text-sm text-t-muted">Nota: {it.notes}</p>}
              </div>
              <p className="tabular-nums">{formatCOP(it.totalCents)}</p>
            </li>
          ))}
        </ul>
        <dl className="flex flex-col gap-1 pt-1">
          {order.tipCents > 0 && (
            <>
              <div className="flex justify-between">
                <dt>Productos</dt>
                <dd className="tabular-nums">{formatCOP(order.subtotalCents)}</dd>
              </div>
              <div className="flex justify-between">
                <dt>Propina</dt>
                <dd className="tabular-nums">{formatCOP(order.tipCents)}</dd>
              </div>
            </>
          )}
          <div className="flex justify-between text-lg font-bold">
            <dt>Total</dt>
            <dd className="tabular-nums">{formatCOP(order.totalCents)}</dd>
          </div>
        </dl>
      </section>

      {order.qrToken && (
        <Link
          href={`/m/${order.qrToken}`}
          className="flex min-h-12 items-center justify-center rounded-t border border-t-border font-semibold"
        >
          Volver y pedir algo más
        </Link>
      )}
    </main>
  );
}
