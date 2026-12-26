"use client";

import { useRouter } from "next/navigation";
import { useRef, useState } from "react";

import { Button, ChoiceGroup, Input, Notice, Textarea, type Choice } from "@/components/ui";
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
import {
  CHECKOUT_METHOD_HINT,
  CHECKOUT_METHOD_LABEL,
  checkoutMethods,
  checkoutPayHint,
  resolveCheckoutMethod,
  submitLabel,
} from "@/lib/orders/payment";
import type { CheckoutPaymentMethod } from "@/lib/orders/types";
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

export function Checkout({ qrToken, store, view, openKey, hasUnavailable, onUnavailable, onCreated }: Props) {
  const router = useRouter();
  const [name, setName] = useState("");
  const [tipMode, setTipMode] = useState<TipMode>("none");
  const [tipPesos, setTipPesos] = useState("");
  const [notes, setNotes] = useState("");
  // null: aún no elige; vale el primero que acepte el local.
  const [chosenMethod, setChosenMethod] = useState<CheckoutPaymentMethod | null>(null);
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
  const methods = checkoutMethods(store);
  const method = resolveCheckoutMethod(methods, chosenMethod);

  let blocked: string | null = null;
  if (!store.isOpen) blocked = "El local está cerrado. Por ahora no recibe pedidos.";
  else if (!method) {
    blocked = "Este local todavía no recibe pedidos desde aquí. Pide ayuda a alguien del local.";
  } else if (hasUnavailable) {
    blocked = "Quita los productos que ya no están disponibles para poder pedir.";
  }

  async function submit() {
    if (sending || blocked || !method) return;
    setShowErrors(true);
    if (nameProblem || !tipEstimate.ok) return;

    const body = buildOrderRequest({
      qrToken,
      customerName: name,
      tip,
      tipCents,
      notes,
      lines: view.lines,
      paymentMethod: method,
    });
    const bodyJSON = JSON.stringify(body);
    const prev = attempt.current;
    const key =
      prev && prev.openKey === openKey ? (prev.body === bodyJSON ? prev.key : newIdempotencyKey()) : openKey;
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

  const tipOptions: Choice<TipMode>[] = [
    { value: "none", label: "Sin propina" },
    ...TIP_PERCENTS.map((p) => ({ value: `percent-${p}` as TipMode, label: `${p}\u00a0%` })),
    { value: "amount", label: "Otro valor" },
  ];

  return (
    <form
      noValidate
      className="flex flex-col gap-5"
      onSubmit={(e) => {
        e.preventDefault();
        void submit();
      }}
    >
      <Input
        id="checkout-name"
        label="Tu nombre"
        hint="Para llamarte cuando tu pedido esté listo."
        error={showErrors && nameProblem ? nameProblem : undefined}
        value={name}
        onChange={(e) => setName(e.target.value)}
        maxLength={MAX_NAME}
        autoComplete="given-name"
        enterKeyHint="done"
      />

      {store.acceptsTips && (
        <div className="flex flex-col gap-3">
          <ChoiceGroup
            legend="Propina"
            name="tip"
            grid
            options={tipOptions}
            value={tipMode}
            onChange={setTipMode}
          />
          {tipMode === "amount" && (
            <Input
              id="checkout-tip"
              label="Valor de la propina en pesos"
              prefix="$"
              value={tipPesos}
              onChange={(e) => setTipPesos(e.target.value.replace(/[^\d.]/g, ""))}
              inputMode="numeric"
              placeholder="Ej: 5000"
              error={showErrors && !tipEstimate.ok ? tipEstimate.message : undefined}
            />
          )}
        </div>
      )}

      {methods.length > 1 && method && (
        <ChoiceGroup
          legend="¿Cómo vas a pagar?"
          name="payment-method"
          grid
          options={methods.map((m) => ({
            value: m,
            label: CHECKOUT_METHOD_LABEL[m],
            hint: CHECKOUT_METHOD_HINT[m],
          }))}
          value={method}
          onChange={setChosenMethod}
        />
      )}

      <Textarea
        id="checkout-notes"
        label="Notas para el local"
        optional
        value={notes}
        onChange={(e) => setNotes(e.target.value)}
        maxLength={MAX_ORDER_NOTES}
        rows={2}
      />

      <div className="rounded-ui-lg bg-ui-subtle p-4">
        <dl className="flex flex-col gap-1.5">
          <div className="flex justify-between text-ui-muted">
            <dt>Productos</dt>
            <dd className="tabular-nums">{formatCOP(view.totalCents)}</dd>
          </div>
          {tipCents > 0 && (
            <div className="flex justify-between text-ui-muted">
              <dt>Propina</dt>
              <dd className="tabular-nums">{formatCOP(tipCents)}</dd>
            </div>
          )}
          <div className="mt-1 flex items-baseline justify-between border-t border-ui-border pt-2.5 text-xl font-bold">
            <dt>Total</dt>
            <dd className="tabular-nums">{formatCOP(totalCents)}</dd>
          </div>
        </dl>
        {method && <p className="mt-2 text-sm text-ui-muted">{checkoutPayHint(method)}</p>}
      </div>

      {(blocked || problem) && <Notice tone="error" title={blocked ?? problem} />}

      <Button
        type="submit"
        size="lg"
        fullWidth
        loading={sending}
        disabled={blocked !== null}
        className="py-2 tabular-nums"
      >
        {/* El texto largo ("…por transferencia · $45.000") baja de línea en vez de salirse. */}
        <span className="whitespace-normal text-balance">
          {sending ? "Enviando tu pedido…" : submitLabel(method ?? "counter", formatCOP(totalCents))}
        </span>
      </Button>
    </form>
  );
}
