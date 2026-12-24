"use client";

import { useRouter } from "next/navigation";
import { useRef, useState } from "react";

import type { CartView } from "@/lib/cart/cart";
import type { PublicStore } from "@/lib/catalog/types";
import { formatCOP } from "@/lib/money";
import { createOrder } from "@/lib/orders/api";
import {
  buildOrderRequest,
  estimateTip,
  MAX_NAME,
  MAX_ORDER_NOTES,
  nameError,
  newIdempotencyKey,
  TIP_PERCENTS,
  type TipChoice,
} from "@/lib/orders/checkout";
import { describeProblem } from "@/lib/orders/errors";
import { saveOrder } from "@/lib/orders/use-saved-orders";

type Props = {
  qrToken: string;
  store: PublicStore;
  view: CartView;
  /** Llave generada al abrir "Tu pedido"; se reutiliza en los reintentos. */
  openKey: string;
  /** Hay productos marcados como agotados en el carrito. */
  hasUnavailable: boolean;
  onUnavailable: (productIds: string[]) => void;
  /** Se llama con el pedido creado, antes de ir al seguimiento. */
  onCreated: () => void;
};

type TipMode = "none" | "percent-5" | "percent-10" | "amount";

function tipChoice(mode: TipMode, pesos: string): TipChoice {
  if (mode === "amount") return { kind: "amount", pesos };
  if (mode === "none") return { kind: "none" };
  return { kind: "percent", percent: Number(mode.slice("percent-".length)) };
}

export function Checkout({
  qrToken,
  store,
  view,
  openKey,
  hasUnavailable,
  onUnavailable,
  onCreated,
}: Props) {
  const router = useRouter();
  const [name, setName] = useState("");
  const [tipMode, setTipMode] = useState<TipMode>("none");
  const [tipPesos, setTipPesos] = useState("");
  const [notes, setNotes] = useState("");
  const [showErrors, setShowErrors] = useState(false);
  const [sending, setSending] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  // Último intento: si el cuerpo no cambió, se reintenta con la misma llave
  // (el servidor devuelve el mismo pedido); si cambió, es otro pedido.
  const attempt = useRef<{ openKey: string; key: string; body: string } | null>(null);

  const tip = store.acceptsTips ? tipChoice(tipMode, tipPesos) : ({ kind: "none" } as const);
  const tipEstimate = estimateTip(view.totalCents, tip);
  const tipCents = tipEstimate.ok ? tipEstimate.tipCents : 0;
  const totalCents = view.totalCents + tipCents;
  const nameProblem = nameError(name);

  let blocked: string | null = null;
  if (!store.isOpen) blocked = "El local está cerrado. Por ahora no recibe pedidos.";
  else if (!store.acceptsCounter) {
    blocked =
      "Este local todavía no recibe pedidos con pago en caja. Pide ayuda a alguien del local.";
  } else if (hasUnavailable) {
    blocked = "Quita los productos que ya no están disponibles para poder pedir.";
  }

  async function submit() {
    if (sending || blocked) return;
    setShowErrors(true);
    if (nameProblem || !tipEstimate.ok) return;

    const body = buildOrderRequest({
      qrToken,
      customerName: name,
      tip,
      tipCents,
      notes,
      lines: view.lines,
    });
    const bodyJSON = JSON.stringify(body);
    const prev = attempt.current;
    const key =
      prev && prev.openKey === openKey
        ? prev.body === bodyJSON
          ? prev.key
          : newIdempotencyKey()
        : openKey;
    attempt.current = { openKey, key, body: bodyJSON };

    setSending(true);
    setProblem(null);
    const result = await createOrder(body, key);
    if (result.kind === "ok") {
      const { trackingToken, number } = result.order;
      saveOrder(qrToken, { trackingToken, number, createdAt: new Date().toISOString() });
      onCreated();
      router.push(`/m/${qrToken}/pedido/${encodeURIComponent(trackingToken)}`);
      return;
    }
    setSending(false);
    const p = describeProblem(result);
    setProblem(p.message);
    if (p.unavailableProductIds.length > 0) onUnavailable(p.unavailableProductIds);
    if (p.refreshCatalog) router.refresh();
  }

  const fieldClass =
    "min-h-12 w-full rounded-t border border-t-border bg-t-background px-3 text-base text-t-text";

  return (
    <form
      noValidate
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        void submit();
      }}
    >
      <div className="flex flex-col gap-1">
        <label htmlFor="checkout-name" className="font-semibold">
          Tu nombre
        </label>
        <input
          id="checkout-name"
          value={name}
          onChange={(e) => setName(e.target.value)}
          maxLength={MAX_NAME}
          autoComplete="given-name"
          enterKeyHint="done"
          aria-invalid={showErrors && nameProblem !== null}
          aria-describedby="checkout-name-hint"
          className={fieldClass}
        />
        <p id="checkout-name-hint" className="text-sm text-t-muted">
          {showErrors && nameProblem ? (
            <strong className="text-t-text">{nameProblem}</strong>
          ) : (
            "Para llamarte cuando tu pedido esté listo."
          )}
        </p>
      </div>

      {store.acceptsTips && (
        <fieldset className="flex flex-col gap-2">
          <legend className="mb-1 font-semibold">Propina</legend>
          <div className="grid grid-cols-2 gap-2">
            {(
              [
                ["none", "Sin propina"],
                ...TIP_PERCENTS.map((p) => [`percent-${p}`, `${p} %`]),
                ["amount", "Otro valor"],
              ] as [TipMode, string][]
            ).map(([mode, label]) => (
              <label
                key={mode}
                className={`flex min-h-12 cursor-pointer items-center justify-center rounded-t border px-3 font-semibold has-focus-visible:outline-3 ${
                  tipMode === mode
                    ? "border-t-brand bg-t-brand text-t-on-brand"
                    : "border-t-border bg-t-background"
                }`}
              >
                <input
                  type="radio"
                  name="tip"
                  value={mode}
                  checked={tipMode === mode}
                  onChange={() => setTipMode(mode)}
                  className="sr-only"
                />
                {label}
              </label>
            ))}
          </div>
          {tipMode === "amount" && (
            <div className="flex flex-col gap-1">
              <label htmlFor="checkout-tip" className="text-sm text-t-muted">
                Valor de la propina en pesos
              </label>
              <input
                id="checkout-tip"
                value={tipPesos}
                onChange={(e) => setTipPesos(e.target.value.replace(/[^\d.]/g, ""))}
                inputMode="numeric"
                placeholder="Ej: 5000"
                aria-invalid={showErrors && !tipEstimate.ok}
                className={fieldClass}
              />
              {showErrors && !tipEstimate.ok && (
                <p className="text-sm font-semibold">{tipEstimate.message}</p>
              )}
            </div>
          )}
        </fieldset>
      )}

      <div className="flex flex-col gap-1">
        <label htmlFor="checkout-notes" className="font-semibold">
          Notas para el local <span className="font-normal text-t-muted">(opcional)</span>
        </label>
        <textarea
          id="checkout-notes"
          value={notes}
          onChange={(e) => setNotes(e.target.value)}
          maxLength={MAX_ORDER_NOTES}
          rows={2}
          className={`${fieldClass} py-2`}
        />
      </div>

      <dl className="flex flex-col gap-1">
        <div className="flex justify-between">
          <dt>Productos</dt>
          <dd className="tabular-nums">{formatCOP(view.totalCents)}</dd>
        </div>
        {tipCents > 0 && (
          <div className="flex justify-between">
            <dt>Propina</dt>
            <dd className="tabular-nums">{formatCOP(tipCents)}</dd>
          </div>
        )}
        <div className="flex items-baseline justify-between text-lg font-bold">
          <dt>Total</dt>
          <dd className="tabular-nums">{formatCOP(totalCents)}</dd>
        </div>
        <p className="text-sm text-t-muted">Pagas en la caja. Allí te confirman el total.</p>
      </dl>

      {(blocked || problem) && (
        <p role="alert" className="rounded-t border border-t-border bg-t-background p-3 font-semibold">
          {blocked ?? problem}
        </p>
      )}

      <button
        type="submit"
        disabled={sending || blocked !== null}
        aria-busy={sending}
        className="min-h-13 rounded-t bg-t-brand px-5 font-semibold text-t-on-brand disabled:opacity-60"
      >
        {sending ? "Enviando tu pedido…" : `Pedir y pagar en caja · ${formatCOP(totalCents)}`}
      </button>
    </form>
  );
}
