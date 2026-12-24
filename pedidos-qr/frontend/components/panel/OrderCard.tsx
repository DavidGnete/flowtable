"use client";

import { useState } from "react";

import {
  canCancel,
  cancelNeedsReason,
  cardHeadline,
  elapsedLabel,
  minutesSince,
  minutesUntil,
  primaryAction,
  type Column,
  type PrimaryAction,
} from "@/lib/panel/board";
import { formatCOP } from "@/lib/money";
import type { BoardOrder } from "@/lib/panel/types";

import { Button, inputClass } from "./ui";

const toneBorder: Record<Column["tone"], string> = {
  due: "border-p-due",
  new: "border-p-new",
  prep: "border-p-prep",
  ready: "border-p-ready",
  muted: "border-p-border",
};

type Props = {
  order: BoardOrder;
  hasPreparation: boolean;
  tone: Column["tone"];
  fresh: boolean;
  busy: boolean;
  now: number;
  offset: number;
  onTouch: () => void;
  onAction: (a: PrimaryAction) => void;
  onCancel: (reason?: string) => void;
};

export function OrderCard({
  order,
  hasPreparation,
  tone,
  fresh,
  busy,
  now,
  offset,
  onTouch,
  onAction,
  onCancel,
}: Props) {
  const head = cardHeadline(order);
  const action = primaryAction(order, hasPreparation);
  const minutes = minutesSince(order.createdAt, now, offset);
  const [cancelOpen, setCancelOpen] = useState(false);
  const [reason, setReason] = useState("");
  const needsReason = cancelNeedsReason(order.status);

  return (
    <article
      onClick={onTouch}
      onFocus={onTouch}
      aria-label={`${head.title}, pedido ${order.number}`}
      className={`flex flex-col gap-3 rounded-xl border-l-8 bg-p-surface p-4 shadow-sm ${toneBorder[tone]} ${
        fresh ? "ring-4 ring-p-new" : ""
      }`}
    >
      {fresh && (
        <p className="self-start rounded-full bg-p-new px-3 py-1 text-sm font-bold text-p-on-action">
          Nuevo · toca para quitar el aviso
        </p>
      )}

      <header className="flex items-start justify-between gap-2">
        <div>
          <p className="text-[length:var(--text-order)] leading-none font-black">{head.title}</p>
          <p className="mt-1 font-semibold">
            {head.subtitle} · {order.customerName}
          </p>
        </div>
        <p className="text-right text-p-muted">
          <span className="block font-semibold text-p-text">{elapsedLabel(minutes)}</span>
          {order.status === "awaiting_payment" && (
            <span className="block text-sm">
              Vence en {minutesUntil(order.expiresAt, now, offset)} min
            </span>
          )}
        </p>
      </header>

      {(order.verifyAge || order.latePayment) && (
        <div className="flex flex-wrap gap-2">
          {order.verifyAge && (
            <span className="rounded-md border-2 border-p-alert px-2 py-1 font-bold text-p-alert">
              Verificar edad
            </span>
          )}
          {order.latePayment && (
            <span className="rounded-md border-2 border-p-alert px-2 py-1 font-bold text-p-alert">
              Pago tardío
            </span>
          )}
        </div>
      )}

      <ul className="flex flex-col gap-1">
        {order.items.map((it, i) => (
          <li key={i}>
            <span className="text-lg font-bold">
              {it.quantity} × {it.name}
            </span>
            {it.modifiers.length > 0 && <span className="block text-p-muted">{it.modifiers.join(", ")}</span>}
            {it.notes && <span className="block italic">Nota: {it.notes}</span>}
          </li>
        ))}
      </ul>
      {order.notes && <p className="rounded-md bg-p-background p-2 italic">Nota del pedido: {order.notes}</p>}

      <p className="flex items-center justify-between border-t-2 border-p-border pt-2">
        <span className={order.paid ? "font-semibold text-p-ready" : "font-semibold text-p-due"}>
          {order.paid ? "Pagado" : "Por cobrar en caja"}
        </span>
        <span className="text-xl font-bold">{formatCOP(order.totalCents)}</span>
      </p>

      {action && (
        <Button
          variant="primary"
          disabled={busy}
          onClick={(e) => {
            e.stopPropagation();
            onAction(action);
          }}
          className="min-h-14 text-lg"
        >
          {busy ? "Guardando…" : action.label}
        </Button>
      )}

      {canCancel(order.status) && (
        <details
          open={cancelOpen}
          onToggle={(e) => setCancelOpen((e.target as HTMLDetailsElement).open)}
          className="text-p-muted"
        >
          <summary className="min-h-11 cursor-pointer content-center">Más opciones</summary>
          <form
            className="mt-2 flex flex-col gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              if (needsReason && !reason.trim()) return;
              onCancel(reason.trim() || undefined);
              setCancelOpen(false);
              setReason("");
            }}
          >
            <label className="flex flex-col gap-1 text-p-text">
              <span className="font-semibold">
                {needsReason ? "Motivo de la cancelación (obligatorio)" : "Motivo (opcional)"}
              </span>
              <input
                className={inputClass}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
                maxLength={140}
                required={needsReason}
                placeholder="Ejemplo: el cliente se fue"
              />
            </label>
            <Button type="submit" variant="danger" disabled={busy || (needsReason && !reason.trim())}>
              Cancelar pedido #{order.number}
            </Button>
          </form>
        </details>
      )}
    </article>
  );
}
