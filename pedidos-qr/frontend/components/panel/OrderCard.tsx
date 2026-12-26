"use client";

import { useId, useState } from "react";

import { Badge, Button, Card, Dialog, Input } from "@/components/ui";
import { formatCOP } from "@/lib/money";
import {
  cancelOption,
  cardHeadline,
  duplicateWarning,
  elapsedLabel,
  latestProofId,
  minutesSince,
  minutesUntil,
  paymentBadges,
  primaryAction,
  secondaryActions,
  type PrimaryAction,
  type SecondaryAction,
} from "@/lib/panel/board";
import type { BoardOrder } from "@/lib/panel/types";

import { ProofDialog, ProofThumb, useProofImages } from "./proofs";

/** Acciones que la caja le pide a la pantalla; las de motivo traen el texto. */
export type CardAction =
  | PrimaryAction
  | Exclude<SecondaryAction, { kind: "reject-payment" }>
  | { kind: "reject-payment"; reason: string; latestProofId: string | null }
  | { kind: "cancel"; reason?: string };

type Props = {
  slug: string;
  order: BoardOrder;
  hasPreparation: boolean;
  prepareBeforePayment: boolean;
  fresh: boolean;
  busy: boolean;
  now: number;
  offset: number;
  onTouch: () => void;
  onAction: (a: CardAction) => void;
};

const REJECT_MAX = 200;

export function OrderCard({
  slug,
  order,
  hasPreparation,
  prepareBeforePayment,
  fresh,
  busy,
  now,
  offset,
  onTouch,
  onAction,
}: Props) {
  const head = cardHeadline(order);
  const action = primaryAction(order, hasPreparation);
  const secondary = secondaryActions(order, prepareBeforePayment);
  const cancel = cancelOption(order);
  const minutes = minutesSince(order.createdAt, now, offset);
  const proofUrls = useProofImages(slug, order.id, order.proofs);
  const dup = duplicateWarning(order.proofs);
  const unpaidHint =
    !order.paid && order.paymentMethod === "transfer" && order.paymentClaimed && order.proofs.length === 0;

  const [dialog, setDialog] = useState<"cancel" | "reject" | "proof" | null>(null);
  const [reason, setReason] = useState("");
  const cancelForm = useId();
  const rejectForm = useId();
  // Captura más nueva que la caja tenía en pantalla al abrir "No llegó". Si
  // llega otra mientras escribe el motivo, la API responde NEW_PROOF.
  const [seenProofId, setSeenProofId] = useState<string | null>(null);

  function open(d: "cancel" | "reject" | "proof") {
    onTouch();
    setReason(d === "cancel" ? (cancel?.defaultReason ?? "") : "");
    if (d === "reject") setSeenProofId(latestProofId(order.proofs));
    setDialog(d);
  }
  function close() {
    setDialog(null);
    setReason("");
  }

  const confirmLabel = `Pago recibido · ${formatCOP(order.totalCents)}`;
  const canConfirm =
    action?.kind === "confirm-payment" || secondary.some((a) => a.kind === "confirm-payment");
  const canReject = secondary.some((a) => a.kind === "reject-payment");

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
            {order.paymentClaimed && !order.paid ? "Ya pagó" : "Nuevo"} · toca para quitar el aviso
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
          {order.status === "awaiting_payment" &&
            (order.paymentClaimed ? (
              <p className="text-sm text-ui-muted">No vence mientras revisas el pago</p>
            ) : (
              <p className="text-sm text-ui-muted">Vence en {minutesUntil(order.expiresAt, now, offset)} min</p>
            ))}
          {order.status === "expired" && (
            <p className="text-sm text-ui-muted">Venció, pero el cliente dice que ya pagó</p>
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

        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-ui-border pt-4">
          <div className="flex flex-wrap gap-1.5">
            {paymentBadges(order).map((b) => (
              <Badge key={b.label} tone={b.tone}>
                {b.label}
              </Badge>
            ))}
          </div>
          <span className="text-xl font-bold tabular-nums">{formatCOP(order.totalCents)}</span>
        </div>

        {order.proofs.length > 0 && (
          <div className="flex flex-col gap-2">
            <ProofThumb url={proofUrls[order.proofs[0].id]} count={order.proofs.length} onOpen={() => open("proof")} />
            {dup?.kind === "exact" && (
              <p className="flex items-start gap-1.5 text-sm font-semibold text-p-alert">
                <span aria-hidden>!</span>
                {dup.text}
              </p>
            )}
            {dup?.kind === "similar" && <p className="text-sm text-ui-muted">{dup.text}</p>}
          </div>
        )}
        {unpaidHint && (
          <p className="text-sm text-ui-muted">Dice que ya pagó, sin captura. Revisa tu app del banco.</p>
        )}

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

        {secondary.length > 0 && (
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-[repeat(auto-fit,minmax(8rem,1fr))]">
            {secondary.map((a) => (
              <Button
                key={a.kind}
                variant="secondary"
                disabled={busy}
                className="px-3 leading-tight text-balance whitespace-normal!"
                onClick={(e) => {
                  e.stopPropagation();
                  if (a.kind === "reject-payment") open("reject");
                  else onAction(a);
                }}
              >
                {a.label}
              </Button>
            ))}
          </div>
        )}

        {cancel && (
          <Button
            variant="ghost"
            className="-mt-2 self-center text-sm text-ui-muted"
            disabled={busy}
            onClick={(e) => {
              e.stopPropagation();
              open("cancel");
            }}
          >
            {cancel.label}
          </Button>
        )}
      </div>

      {order.proofs.length > 0 && (
        <ProofDialog
          open={dialog === "proof"}
          onClose={close}
          order={order}
          urls={proofUrls}
          footer={
            canConfirm ? (
              <>
                {canReject && (
                  <Button variant="secondary" onClick={() => open("reject")} disabled={busy}>
                    No llegó
                  </Button>
                )}
                <Button
                  loading={busy}
                  onClick={() => {
                    close();
                    onAction({ kind: "confirm-payment", label: confirmLabel });
                  }}
                >
                  {confirmLabel}
                </Button>
              </>
            ) : undefined
          }
        />
      )}

      {canReject && (
        <Dialog
          open={dialog === "reject"}
          onClose={close}
          title={`¿No llegó el pago del pedido #${order.number}?`}
          description="Tu cliente verá el motivo y podrá intentar de nuevo o pagar en la caja."
          footer={
            <>
              <Button variant="ghost" onClick={close}>
                Volver
              </Button>
              <Button type="submit" form={rejectForm} variant="danger" disabled={busy || !reason.trim()}>
                Avisar que no llegó
              </Button>
            </>
          }
        >
          <form
            id={rejectForm}
            onSubmit={(e) => {
              e.preventDefault();
              const r = reason.trim();
              if (!r) return;
              onAction({ kind: "reject-payment", reason: r, latestProofId: seenProofId });
              close();
            }}
          >
            <Input
              label="¿Qué pasó?"
              hint="Escríbelo corto y claro."
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              maxLength={REJECT_MAX}
              required
              placeholder="Ejemplo: no vemos el dinero en la cuenta"
            />
          </form>
        </Dialog>
      )}

      {cancel && (
        <Dialog
          open={dialog === "cancel"}
          onClose={close}
          title={
            cancel.label === "No pagó" ? `¿El pedido #${order.number} no se pagó?` : `¿Cancelar el pedido #${order.number}?`
          }
          description={
            cancel.label === "No pagó"
              ? "Se cierra como no pagado y sale de la caja. Queda guardado con el motivo."
              : "El cliente verá que el local canceló su pedido."
          }
          footer={
            <>
              <Button variant="ghost" onClick={close}>
                Volver
              </Button>
              <Button
                type="submit"
                form={cancelForm}
                variant="danger"
                disabled={busy || (cancel.needsReason && !reason.trim())}
              >
                {cancel.label === "No pagó" ? "Cerrar como no pagado" : `Cancelar pedido #${order.number}`}
              </Button>
            </>
          }
        >
          <form
            id={cancelForm}
            onSubmit={(e) => {
              e.preventDefault();
              if (cancel.needsReason && !reason.trim()) return;
              onAction({ kind: "cancel", reason: reason.trim() || undefined });
              close();
            }}
          >
            <Input
              label={cancel.label === "No pagó" ? "Motivo" : "Motivo de la cancelación"}
              optional={!cancel.needsReason}
              hint={cancel.needsReason && cancel.label !== "No pagó" ? "Es obligatorio porque el pedido ya está en curso." : undefined}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              maxLength={140}
              required={cancel.needsReason}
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
