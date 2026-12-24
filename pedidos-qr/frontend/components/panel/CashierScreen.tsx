"use client";

import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";

import { BOARD_STREAM_URL, confirmCash, getBoard, transitionOrder } from "@/lib/panel/api";
import {
  clockOffset,
  deliveredOutsideColumns,
  groupByColumn,
  newOrderIds,
  type PrimaryAction,
} from "@/lib/panel/board";
import { errorText } from "@/lib/panel/errors";
import { beep, enableSound } from "@/lib/panel/sound";
import type { Board, BoardOrder } from "@/lib/panel/types";
import { isNoStore } from "@/lib/panel/use-resource";
import { useEventStream } from "@/lib/realtime/use-event-stream";
import { useOnline } from "@/lib/use-online";

import { OrderCard } from "./OrderCard";
import { Button, LoadError, Loading, Notice } from "./ui";

const toneText: Record<string, string> = {
  due: "text-p-due border-p-due",
  new: "text-p-new border-p-new",
  prep: "text-p-prep border-p-prep",
  ready: "text-p-ready border-p-ready",
  muted: "text-p-muted border-p-border",
};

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

  return (
    <div className="flex flex-col gap-4">
      {offline && (
        <p
          role="alert"
          className="sticky top-0 z-20 rounded-lg bg-p-alert px-4 py-3 text-center text-lg font-bold text-p-on-action"
        >
          Sin conexión. Los pedidos pueden no estar al día
        </p>
      )}

      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-bold">Caja</h1>
        {soundOn ? (
          <p className="font-semibold text-p-ready">Turno iniciado · sonido activo</p>
        ) : (
          <Button variant="primary" onClick={startShift} className="min-h-14 px-6 text-lg">
            Activar sonido y empezar turno
          </Button>
        )}
      </div>
      {soundError && <Notice tone="error">{soundError}</Notice>}
      {actionError && <Notice tone="error">{actionError}</Notice>}

      {!board && loadError && <LoadError message={loadError} onRetry={() => void refresh()} />}
      {!board && !loadError && <Loading text="Cargando pedidos…" />}

      {board && (
        <>
          {board.orders.length === 0 && (
            <p className="text-p-muted">
              No hay pedidos por ahora. Cuando un cliente pida desde un QR, aparecerá aquí.
            </p>
          )}
          <div
            className={`grid grid-cols-1 gap-4 md:grid-cols-2 ${
              board.hasPreparation ? "xl:grid-cols-4" : "xl:grid-cols-3"
            }`}
          >
            {groupByColumn(board.orders, board.hasPreparation).map(({ column, orders }) => (
              <section key={column.id} aria-labelledby={`col-${column.id}`} className="flex flex-col gap-3">
                <h2
                  id={`col-${column.id}`}
                  className={`flex items-center justify-between border-b-4 pb-1 text-lg font-bold ${toneText[column.tone]}`}
                >
                  <span>{column.title}</span>
                  <span>{orders.length}</span>
                </h2>
                {orders.map((o) => (
                  <OrderCard
                    key={o.id}
                    order={o}
                    hasPreparation={board.hasPreparation}
                    tone={column.tone}
                    fresh={fresh.has(o.id)}
                    busy={busyId === o.id}
                    now={now}
                    offset={offset}
                    onTouch={() => touch(o.id)}
                    onAction={(a) => void act(o, a)}
                    onCancel={(reason) => void act(o, { kind: "cancel", reason })}
                  />
                ))}
              </section>
            ))}
          </div>

          {deliveredOutsideColumns(board.orders, board.hasPreparation).length > 0 && (
            <details className="rounded-xl border-2 border-p-border bg-p-surface p-4">
              <summary className="min-h-11 cursor-pointer content-center font-semibold">
                Entregados en las últimas 3 horas (
                {deliveredOutsideColumns(board.orders, board.hasPreparation).length})
              </summary>
              <ul className="mt-2 flex flex-col gap-1">
                {deliveredOutsideColumns(board.orders, board.hasPreparation).map((o) => (
                  <li key={o.id}>
                    #{o.number} · {o.pointLabel} · {o.customerName}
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
