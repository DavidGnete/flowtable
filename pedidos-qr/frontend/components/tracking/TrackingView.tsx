"use client";

import Link from "next/link";
import { useRef, useState, useSyncExternalStore } from "react";

import { StoreLogo } from "@/components/catalog/StoreHeader";
import { buttonClasses, Card, Notice } from "@/components/ui";
import { AlertIcon } from "@/components/ui/icons";
import { imageURL } from "@/lib/images";
import { formatCOP } from "@/lib/money";
import { fetchTracking, trackingStreamURL } from "@/lib/orders/api";
import { paymentPanel, showsCountdown } from "@/lib/orders/payment";
import { nextStepText, orderProgress, type ProgressStep } from "@/lib/orders/progress";
import { looksEnded, minutesLeft, minutesLeftText, statusText } from "@/lib/orders/status";
import type { Tracking } from "@/lib/orders/types";
import { useEventStream } from "@/lib/realtime/use-event-stream";
import { useOnline } from "@/lib/use-online";

import { ClaimDialog } from "./ClaimDialog";
import { AmountRow, PaymentSection } from "./PaymentSection";

type Props = { trackingToken: string; initial: Tracking };

// Reloj que avanza cada 15 s, para los minutos que faltan para pagar. En el
// servidor no hay reloj (null): así no hay diferencias al hidratar.
const TICK = 15_000;
function subscribeClock(onTick: () => void) {
  const id = window.setInterval(onTick, TICK);
  return () => window.clearInterval(id);
}
// Redondea hacia adelante: mejor decir un minuto de menos que uno de más.
const clockNow = () => Math.ceil(Date.now() / TICK) * TICK;
const serverClock = () => null;

export function TrackingView({ trackingToken, initial }: Props) {
  const [order, setOrder] = useState(initial);
  const online = useOnline();
  const now = useSyncExternalStore(subscribeClock, clockNow, serverClock);
  const seq = useRef(0);
  const [claimMode, setClaimMode] = useState<"first" | "more">("first");
  const [claimOpen, setClaimOpen] = useState(false);

  // El evento no trae datos en los que confiar: con cada `order`, `resync` o
  // reconexión se vuelve a pedir el seguimiento completo.
  async function refresh() {
    const mine = ++seq.current;
    const r = await fetchTracking(trackingToken);
    if (r.kind === "ok" && mine === seq.current) setOrder(r.tracking);
  }
  const stream = useEventStream(trackingStreamURL(trackingToken, order), () => void refresh());
  const offline = !online || stream === "offline";

  const showLabel = order.point.showLabel && order.point.label;
  const logo = imageURL(order.theme.logoKey ?? null);
  const awaiting = order.status === "awaiting_payment";
  const progress = orderProgress(order);
  const ended = looksEnded(order);
  const panel = paymentPanel(order);
  const transferDue = awaiting && order.paymentMethod === "transfer" && !order.paymentClaimed;

  return (
    <>
      {offline && (
        <Notice tone="offline" sticky className="z-30 py-3" title="Sin conexión">
          El estado de tu pedido puede no estar al día.
        </Notice>
      )}
      <main className="mx-auto flex max-w-md flex-col gap-5 px-4 pt-8 pb-12">
        <header className="flex flex-col items-center text-center">
          {logo && <StoreLogo src={logo} className="mb-2 size-12" sizes="48px" />}
          <p className="font-ui-title text-lg font-bold">{order.store.name}</p>
          {showLabel && <p className="text-ui-muted">{order.point.label}</p>}
        </header>

        <Card padding="none" className="overflow-hidden">
          <div className="px-5 pt-6 pb-5 text-center">
            <p className="text-sm font-semibold tracking-wide text-ui-muted uppercase">Tu pedido</p>
            <p className="mt-1 font-ui-title text-8xl leading-none font-bold tabular-nums">{order.number}</p>
            {order.customerName && <p className="mt-3 text-ui-muted">A nombre de {order.customerName}</p>}
          </div>

          <section
            aria-live="polite"
            className={`px-5 pt-5 pb-6 text-center ${
              ended ? "border-t border-ui-border bg-ui-subtle" : "border-t-4 border-ui-accent"
            }`}
          >
            {ended && <AlertIcon className="mx-auto mb-2 size-6" />}
            <h1 className="font-ui-title text-2xl leading-snug font-bold text-balance">
              {statusText(order)}
            </h1>
            <p className="mt-2 text-ui-muted text-pretty">{nextStepText(order)}</p>

            {transferDue ? (
              <div className="mt-5 rounded-ui-lg bg-ui-subtle p-4">
                <AmountRow totalCents={order.totalCents} />
                {now !== null && (
                  <p className="mt-2 text-left text-sm font-semibold">
                    {minutesLeftText(minutesLeft(order.expiresAt, now))}
                  </p>
                )}
              </div>
            ) : (
              awaiting &&
              order.paymentMethod !== "transfer" && (
                <div className="mt-5 rounded-ui-lg bg-ui-subtle p-4">
                  <p className="text-sm text-ui-muted">Total a pagar</p>
                  <p className="text-3xl font-bold tabular-nums">{formatCOP(order.totalCents)}</p>
                  {now !== null && showsCountdown(order) && (
                    <p className="mt-1 text-sm font-semibold">
                      {minutesLeftText(minutesLeft(order.expiresAt, now))}
                    </p>
                  )}
                </div>
              )
            )}

            {progress && <Progress steps={progress.steps} current={progress.current} />}
          </section>
        </Card>

        <PaymentSection
          panel={panel}
          totalCents={order.totalCents}
          transfer={order.transfer}
          onClaim={(mode) => {
            setClaimMode(mode);
            setClaimOpen(true);
          }}
        />
        <ClaimDialog
          open={claimOpen}
          mode={claimMode}
          trackingToken={trackingToken}
          onClose={() => setClaimOpen(false)}
          onDone={(t) => {
            seq.current++; // descarta una respuesta vieja que llegue después
            setOrder(t);
            setClaimOpen(false);
          }}
          onStale={() => void refresh()}
        />

        <Card as="section" aria-labelledby="items-h" padding="none">
          <h2 id="items-h" className="px-5 pt-5 font-ui-title text-lg font-bold">
            Detalle
          </h2>
          <ul className="px-5">
            {order.items.map((it, i) => (
              <li
                key={i}
                className="flex justify-between gap-3 border-b border-ui-border py-3 last:border-b-0"
              >
                <div>
                  <p className="font-semibold">
                    <span className="tabular-nums">{it.quantity}</span> × {it.name}
                  </p>
                  {it.modifiers.length > 0 && (
                    <p className="text-sm text-ui-muted">{it.modifiers.join(", ")}</p>
                  )}
                  {it.notes && <p className="text-sm text-ui-muted">Nota: {it.notes}</p>}
                </div>
                <p className="tabular-nums">{formatCOP(it.totalCents)}</p>
              </li>
            ))}
          </ul>
          <dl className="flex flex-col gap-1.5 border-t border-ui-border bg-ui-subtle px-5 py-4">
            {order.tipCents > 0 && (
              <>
                <div className="flex justify-between text-ui-muted">
                  <dt>Productos</dt>
                  <dd className="tabular-nums">{formatCOP(order.subtotalCents)}</dd>
                </div>
                <div className="flex justify-between text-ui-muted">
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
        </Card>

        {order.qrToken && (
          <Link
            href={`/m/${order.qrToken}`}
            className={buttonClasses({
              variant: "secondary",
              size: "lg",
              fullWidth: true,
            })}
          >
            Volver y pedir algo más
          </Link>
        )}
      </main>
    </>
  );
}

/** Barra de pasos: lo hecho y lo actual con el color de marca, lo que falta en gris. */
function Progress({ steps, current }: { steps: ProgressStep[]; current: number }) {
  return (
    <ol aria-label="Avance del pedido" className="mt-6 flex gap-1">
      {steps.map((s, i) => {
        const done = i < current;
        const now = i === current;
        return (
          <li
            key={s.status}
            aria-current={now ? "step" : undefined}
            className="flex min-w-0 flex-1 flex-col gap-1.5"
          >
            <span
              aria-hidden
              className={`h-1.5 rounded-full ${done || now ? "bg-ui-accent" : "bg-ui-border"}`}
            />
            <span
              className={`text-center text-[0.6875rem] whitespace-nowrap sm:text-xs ${now ? "font-bold text-ui-text" : "text-ui-muted"}`}
            >
              {s.label}
              {done && <span className="sr-only"> (hecho)</span>}
            </span>
          </li>
        );
      })}
    </ol>
  );
}
