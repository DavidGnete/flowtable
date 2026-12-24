"use client";

import { useId, useState } from "react";

import { Badge, Button, Card, Dialog, Input } from "@/components/ui";
import { formatCOP } from "@/lib/money";
import {
  canCancel,
  cancelNeedsReason,
  cardHeadline,
  elapsedLabel,
  minutesSince,
  minutesUntil,
  primaryAction,
  type PrimaryAction,
} from "@/lib/panel/board";
import type { BoardOrder } from "@/lib/panel/types";

type Props = {
  order: BoardOrder;
  hasPreparation: boolean;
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
  const formId = useId();

  function closeCancel() {
    setCancelOpen(false);
    setReason("");
  }

  return (
    <Card
      as="article"
      padding="none"
      highlight={fresh}
      onClick={onTouch}
      onFocus={onTouch}
      aria-label={`${head.title}, pedido ${order.number}`}
      className="flex flex-col"
    >
      <div className="flex flex-col gap-4 p-5">
        {fresh && (
          <Badge tone="new" className="self-start">
            Nuevo · toca para quitar el aviso
          </Badge>
        )}

        <header>
          {/* Si el punto y los minutos no caben juntos, los minutos bajan de línea (el punto nunca se parte). */}
          <div className="flex flex-wrap items-start justify-between gap-x-3 gap-y-1">
            <p className="min-w-0 text-4xl leading-none font-bold tracking-tight break-words">{head.title}</p>
            <p className="shrink-0 pt-1 font-semibold whitespace-nowrap">{elapsedLabel(minutes)}</p>
          </div>
          <p className="mt-2 text-ui-muted">
            <span className="font-semibold text-ui-text">{head.subtitle}</span> · {order.customerName}
          </p>
          {order.status === "awaiting_payment" && (
            <p className="text-sm text-ui-muted">Vence en {minutesUntil(order.expiresAt, now, offset)} min</p>
          )}
        </header>

        {(order.verifyAge || order.latePayment) && (
          <div className="flex flex-wrap gap-2">
            {order.verifyAge && <Badge tone="alert">Verificar edad</Badge>}
            {order.latePayment && <Badge tone="alert">Pago tardío</Badge>}
          </div>
        )}

        <ul className="flex flex-col gap-2 border-t border-ui-border pt-4">
          {order.items.map((it, i) => (
            <li key={i}>
              <span className="text-lg font-semibold">
                {it.quantity} × {it.name}
              </span>
              {it.modifiers.length > 0 && (
                <span className="block text-ui-muted">{it.modifiers.join(", ")}</span>
              )}
              {it.notes && <span className="block text-ui-muted italic">Nota: {it.notes}</span>}
            </li>
          ))}
        </ul>
        {order.notes && (
          <p className="rounded-ui bg-ui-subtle px-3 py-2 italic">Nota del pedido: {order.notes}</p>
        )}

        <p className="flex flex-wrap items-center justify-between gap-2 border-t border-ui-border pt-4">
          <Badge tone={order.paid ? "ready" : "due"}>{order.paid ? "Pagado" : "Sin pagar"}</Badge>
          <span className="text-xl font-bold tabular-nums">{formatCOP(order.totalCents)}</span>
        </p>

        {action && (
          <Button
            size="xl"
            fullWidth
            loading={busy}
            // En columnas angostas el texto ("Confirmar pago · $115.500") baja de línea en vez de salirse.
            className="px-3! py-2 leading-tight text-balance whitespace-normal! xl:text-lg"
            onClick={(e) => {
              e.stopPropagation();
              onAction(action);
            }}
          >
            <ActionLabel label={action.label} />
          </Button>
        )}

        {canCancel(order.status) && (
          <Button
            variant="ghost"
            className="-mt-2 self-center text-sm text-ui-muted"
            disabled={busy}
            onClick={() => setCancelOpen(true)}
          >
            Cancelar pedido
          </Button>
        )}
      </div>

      {canCancel(order.status) && (
        <Dialog
          open={cancelOpen}
          onClose={closeCancel}
          title={`¿Cancelar el pedido #${order.number}?`}
          description="El cliente verá que el local canceló su pedido."
          footer={
            <>
              <Button variant="ghost" onClick={closeCancel}>
                Volver
              </Button>
              <Button
                type="submit"
                form={formId}
                variant="danger"
                disabled={busy || (needsReason && !reason.trim())}
              >
                Cancelar pedido #{order.number}
              </Button>
            </>
          }
        >
          <form
            id={formId}
            onSubmit={(e) => {
              e.preventDefault();
              if (needsReason && !reason.trim()) return;
              onCancel(reason.trim() || undefined);
              closeCancel();
            }}
          >
            <Input
              label="Motivo de la cancelación"
              optional={!needsReason}
              hint={needsReason ? "Es obligatorio porque el pedido ya está pagado." : undefined}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              maxLength={140}
              required={needsReason}
              placeholder="Ejemplo: el cliente se fue"
            />
          </form>
        </Dialog>
      )}
    </Card>
  );
}

/** "Confirmar pago · $115.500" en dos líneas (acción y monto) para que quepa en columnas angostas. */
function ActionLabel({ label }: { label: string }) {
  const [verb, amount] = label.split(" · ");
  if (!amount) return label;
  return (
    <span className="flex flex-col items-center">
      <span>{verb}</span>
      <span className="text-base font-semibold tabular-nums opacity-90">{amount}</span>
    </span>
  );
}
