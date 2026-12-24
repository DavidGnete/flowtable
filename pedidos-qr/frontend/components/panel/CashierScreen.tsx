"use client";

import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";

import { Badge, Button, cx, Dialog, EmptyState, Notice, PageHeader, type BadgeTone } from "@/components/ui";
import { BOARD_STREAM_URL, confirmCash, discardPending, getBoard, transitionOrder } from "@/lib/panel/api";
import {
  clockOffset,
  deliveredOutsideColumns,
  groupByColumn,
  newOrderIds,
  type Column,
  type PrimaryAction,
} from "@/lib/panel/board";
import { errorText } from "@/lib/panel/errors";
import { beep, enableSound } from "@/lib/panel/sound";
import type { Board, BoardOrder } from "@/lib/panel/types";
import { isNoStore } from "@/lib/panel/use-resource";
import { useEventStream } from "@/lib/realtime/use-event-stream";
import { useOnline } from "@/lib/use-online";

import { LoadError, Loading } from "./feedback";
import { ReceiptIcon, SoundIcon } from "./icons";
import { OrderCard } from "./OrderCard";

const columnTone: Record<Column["tone"], BadgeTone> = {
  due: "due",
  new: "new",
  prep: "prep",
  ready: "ready",
  muted: "neutral",
};

/** Pedidos sin pagar (pago en caja) agrupados por punto, solo los puntos con 2 o más. */
type PendingGroup = { servicePointId: string; pointLabel: string; count: number };

function pendingGroups(orders: BoardOrder[]): PendingGroup[] {
  const byPoint = new Map<string, PendingGroup>();
  for (const o of orders) {
    if (o.status !== "awaiting_payment" || o.paymentMethod !== "counter" || o.paid) continue;
    const g = byPoint.get(o.servicePointId);
    if (g) g.count++;
    else
      byPoint.set(o.servicePointId, { servicePointId: o.servicePointId, pointLabel: o.pointLabel, count: 1 });
  }
  return [...byPoint.values()].filter((g) => g.count >= 2);
}

export function CashierScreen({ slug }: { slug: string }) {
  const router = useRouter();
  const [board, setBoard] = useState<Board | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [offset, setOffset] = useState(0);
  const [now, setNow] = useState(() => Date.now());
  const [soundOn, setSoundOn] = useState(false);
  const [soundError, setSoundError] = useState<string | null>(null);
  const [fresh, setFresh] = useState<ReadonlySet<string>>(new Set());
  const [actionError, setActionError] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [discarding, setDiscarding] = useState<PendingGroup | null>(null);
  const [discardBusy, setDiscardBusy] = useState(false);

  const known = useRef<Set<string> | null>(null);
  const soundRef = useRef(false);
  const inflight = useRef<Promise<void> | null>(null);
  const again = useRef(false);

  // Pide el tablero completo. No se confía en el contenido de los eventos:
  // cada aviso del stream solo dispara esta recarga. Si llega un aviso con
  // una recarga en curso, se repite una vez al terminar.
  const refresh = useCallback(async () => {
    if (inflight.current) {
      again.current = true;
      return inflight.current;
    }
    const run = (async () => {
      do {
        again.current = false;
        try {
          const b = await getBoard(slug);
          const clientNow = Date.now();
          const prev = known.current;
          const added = prev ? newOrderIds(prev, b.orders) : [];
          known.current = new Set([...(prev ?? []), ...b.orders.map((o) => o.id)]);
          setBoard(b);
          setOffset(clockOffset(b.serverTime, clientNow));
          setNow(clientNow);
          setLoadError(null);
          if (added.length > 0) {
            setFresh((f) => new Set([...f, ...added]));
            if (soundRef.current) beep();
          }
        } catch (err) {
          if (isNoStore(err)) router.replace("/panel");
          setLoadError(errorText(err));
        }
      } while (again.current);
    })();
    inflight.current = run;
    try {
      await run;
    } finally {
      inflight.current = null;
    }
  }, [slug, router]);

  const streamStatus = useEventStream(BOARD_STREAM_URL, () => void refresh(), {
    headers: { "X-Store-Slug": slug },
  });
  const online = useOnline();
  const offline = !online || streamStatus === "offline";

  // Primera carga, y una red de seguridad cada 60 s por si se pierde un aviso.
  useEffect(() => {
    const first = setTimeout(() => void refresh(), 0);
    const every = setInterval(() => void refresh(), 60_000);
    return () => {
      clearTimeout(first);
      clearInterval(every);
    };
  }, [refresh]);

  // Los minutos de cada tarjeta avanzan solos.
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 15_000);
    return () => clearInterval(t);
  }, []);

  async function startShift() {
    setSoundError(null);
    const ok = await enableSound();
    soundRef.current = ok;
    setSoundOn(ok);
    if (ok) beep();
    else setSoundError("Este navegador no permite sonido. Mantén la pantalla a la vista.");
  }

  function touch(id: string) {
    setFresh((f) => {
      if (!f.has(id)) return f;
      const next = new Set(f);
      next.delete(id);
      return next;
    });
  }

  async function act(order: BoardOrder, action: PrimaryAction | { kind: "cancel"; reason?: string }) {
    touch(order.id);
    setBusyId(order.id);
    setActionError(null);
    try {
      let updated: BoardOrder;
      if (action.kind === "confirm-cash") updated = await confirmCash(slug, order.id);
      else if (action.kind === "transition") updated = await transitionOrder(slug, order.id, action.to);
      else updated = await transitionOrder(slug, order.id, "cancelled", action.reason);
      setBoard((b) =>
        b
          ? {
              ...b,
              orders: b.orders
                .map((o) => (o.id === updated.id ? updated : o))
                .filter((o) => o.status !== "cancelled"),
            }
          : b,
      );
    } catch (err) {
      setActionError(`Pedido #${order.number}: ${errorText(err)}`);
      void refresh();
    } finally {
      setBusyId(null);
    }
  }

  async function confirmDiscard() {
    if (!discarding) return;
    const group = discarding;
    setDiscardBusy(true);
    setActionError(null);
    try {
      await discardPending(slug, group.servicePointId);
      setDiscarding(null);
    } catch (err) {
      setDiscarding(null);
      setActionError(`${group.pointLabel}: ${errorText(err)}`);
    } finally {
      setDiscardBusy(false);
      void refresh();
    }
  }

  const delivered = board ? deliveredOutsideColumns(board.orders, board.hasPreparation) : [];

  return (
    <div className="flex flex-col gap-6">
      {offline && (
        <Notice
          tone="offline"
          sticky
          className="-mx-4 sm:mx-0 sm:rounded-ui sm:border"
          title="Sin conexión. Los pedidos pueden no estar al día"
        >
          Revisa el internet de este equipo. La caja se pondrá al día sola cuando vuelva.
        </Notice>
      )}

      <PageHeader
        className="pb-0"
        title="Caja"
        description="Los pedidos llegan aquí al instante. Toca el botón grande para avanzar cada uno."
        actions={
          soundOn ? (
            <Badge tone="ready" className="min-h-11 px-4">
              Turno iniciado · sonido activo
            </Badge>
          ) : (
            <Button size="lg" onClick={startShift} className="max-sm:w-full whitespace-normal!">
              <SoundIcon />
              Activar sonido y empezar turno
            </Button>
          )
        }
      />
      {soundError && <Notice tone="error" title={soundError} />}
      {actionError && <Notice tone="error" title={actionError} />}

      {!board && loadError && <LoadError message={loadError} onRetry={() => void refresh()} />}
      {!board && !loadError && <Loading text="Cargando pedidos…" />}

      {board && board.orders.length === 0 && (
        <EmptyState
          icon={<ReceiptIcon />}
          title="No hay pedidos por ahora"
          description="Cuando un cliente pida desde un QR, aparecerá aquí al instante. Deja esta pantalla abierta."
        />
      )}

      {board && board.orders.length > 0 && (
        <>
          <div
            className={cx(
              "grid grid-cols-1 gap-6 md:grid-cols-2",
              board.hasPreparation ? "xl:grid-cols-4" : "xl:grid-cols-3",
            )}
          >
            {groupByColumn(board.orders, board.hasPreparation).map(({ column, orders }) => (
              <section key={column.id} aria-labelledby={`col-${column.id}`} className="flex flex-col gap-4">
                <h2
                  id={`col-${column.id}`}
                  className="flex items-center justify-between gap-2 border-b border-ui-border pb-3"
                >
                  <Badge tone={columnTone[column.tone]} className="text-base">
                    {column.title}
                  </Badge>
                  <span className="text-lg font-bold text-ui-muted">{orders.length}</span>
                </h2>
                {orders.length === 0 && (
                  <p className="rounded-ui-lg border border-dashed border-ui-border px-4 py-6 text-center text-sm text-ui-muted">
                    Nada por aquí
                  </p>
                )}
                {orders.map((o) => (
                  <OrderCard
                    key={o.id}
                    order={o}
                    hasPreparation={board.hasPreparation}
                    fresh={fresh.has(o.id)}
                    busy={busyId === o.id}
                    now={now}
                    offset={offset}
                    onTouch={() => touch(o.id)}
                    onAction={(a) => void act(o, a)}
                    onCancel={(reason) => void act(o, { kind: "cancel", reason })}
                  />
                ))}
                {column.id === "due" &&
                  pendingGroups(orders).map((g) => (
                    <Button
                      key={g.servicePointId}
                      variant="secondary"
                      fullWidth
                      className="py-2 text-sm text-balance whitespace-normal!"
                      onClick={() => setDiscarding(g)}
                    >
                      Descartar los {g.count} pedidos sin pagar de {g.pointLabel}
                    </Button>
                  ))}
              </section>
            ))}
          </div>

          <Dialog
            open={discarding !== null}
            onClose={() => {
              if (!discardBusy) setDiscarding(null);
            }}
            title={discarding ? `¿Descartar los pedidos sin pagar de ${discarding.pointLabel}?` : ""}
            description="Úsalo cuando alguien hizo pedidos que nadie va a pagar. Los clientes verán que su pedido fue cancelado. Los pedidos ya pagados no se tocan."
            footer={
              <>
                <Button variant="ghost" onClick={() => setDiscarding(null)} disabled={discardBusy}>
                  Volver
                </Button>
                <Button variant="danger" onClick={() => void confirmDiscard()} disabled={discardBusy}>
                  {discarding ? `Descartar ${discarding.count} pedidos` : "Descartar"}
                </Button>
              </>
            }
          />

          {delivered.length > 0 && (
            <details className="rounded-ui-lg border border-ui-border bg-ui-surface px-5 py-2 shadow-ui">
              <summary className="min-h-11 cursor-pointer content-center font-semibold">
                Entregados en las últimas 3 horas ({delivered.length})
              </summary>
              <ul className="mb-3 divide-y divide-ui-border">
                {delivered.map((o) => (
                  <li key={o.id} className="py-2 text-ui-muted">
                    <span className="font-semibold text-ui-text">#{o.number}</span> · {o.pointLabel} ·{" "}
                    {o.customerName}
                  </li>
                ))}
              </ul>
            </details>
          )}
        </>
      )}
    </div>
  );
}
