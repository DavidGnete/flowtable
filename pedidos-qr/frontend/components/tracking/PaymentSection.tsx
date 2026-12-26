"use client";

import Image from "next/image";

import { Button, Card, Notice } from "@/components/ui";
import { imageURL } from "@/lib/images";
import { formatCOP } from "@/lib/money";
import {
  accountTypeText,
  amountToCopy,
  AT_COUNTER_TEXT,
  displayAccountNumber,
  providerName,
  type PaymentPanel,
} from "@/lib/orders/payment";
import type { TransferInfo, TransferMethod } from "@/lib/orders/types";

import { CopyButton } from "./CopyButton";

type Props = {
  panel: PaymentPanel;
  totalCents: number;
  transfer: TransferInfo | null;
  /** Abre la hoja "Ya pagué": first = primer aviso; more = otra captura. */
  onClaim: (mode: "first" | "more") => void;
};

/**
 * Bloque de pago bajo el estado del pedido (contracts.md §6.3). Lo principal
 * es copiar el número: el cliente ve el QR en su propio celular y no puede
 * escanearlo; el QR solo sirve para descargarlo y abrirlo desde la app.
 */
export function PaymentSection({ panel, totalCents, transfer, onClaim }: Props) {
  switch (panel.kind) {
    case "none":
      return null;

    case "counter-later":
      return (
        <Card as="section" aria-labelledby="pay-h" padding="lg" className="flex flex-col gap-1">
          <PendingTitle />
          <p className="text-ui-muted">Paga en la caja al final.</p>
          <p className="mt-2 text-2xl font-bold tabular-nums">{formatCOP(totalCents)}</p>
        </Card>
      );

    case "late-claim":
      return (
        <Card as="section" aria-labelledby="pay-h" padding="lg" className="flex flex-col gap-3">
          <h2 id="pay-h" className="font-ui-title text-lg font-bold">
            ¿Ya hiciste la transferencia?
          </h2>
          {panel.atCounter ? (
            <AtCounter />
          ) : (
            <>
              <p className="text-ui-muted">
                Avísale al local para que la revise. Si no la encuentra, pregunta en la caja.
              </p>
              <Button size="lg" fullWidth onClick={() => onClaim("first")}>
                Ya pagué
              </Button>
            </>
          )}
        </Card>
      );

    case "verifying":
      return (
        <Card as="section" aria-labelledby="pay-h" padding="lg" className="flex flex-col gap-3">
          {panel.later ? (
            <>
              <PendingTitle />
              <p className="font-semibold">Estamos verificando tu pago</p>
            </>
          ) : (
            <h2 id="pay-h" className="font-ui-title text-lg font-bold">
              Ya le avisamos al local
            </h2>
          )}
          <p className="text-ui-muted text-pretty">
            Están revisando en su app del banco que llegaron {formatCOP(totalCents)}. Si no lo encuentran, te
            avisamos aquí.
          </p>
          {panel.canUploadMore && (
            <Button variant="secondary" size="lg" fullWidth onClick={() => onClaim("more")}>
              Subir otra captura
            </Button>
          )}
          {panel.atCounter && <AtCounter />}
        </Card>
      );

    case "transfer":
      return (
        <section aria-labelledby="pay-h" className="flex flex-col gap-4">
          {panel.rejection && (
            <Notice tone="error" title={`El local no encontró tu pago: ${panel.rejection.reason}`}>
              Revisa y vuelve a intentarlo, o paga en la caja.
            </Notice>
          )}

          <Card padding="none" className="overflow-hidden">
            <div className="flex flex-col gap-1 p-5">
              {panel.later ? (
                <PendingTitle />
              ) : (
                <h2 id="pay-h" className="font-ui-title text-lg font-bold">
                  {transfer && transfer.methods.length > 1 ? "Transfiere a una de estas cuentas" : "Transfiere a esta cuenta"}
                </h2>
              )}
              {panel.later && <AmountRow totalCents={totalCents} />}
            </div>

            {transfer && transfer.methods.length > 0 ? (
              <ul className="flex flex-col gap-3 px-5">
                {transfer.methods.map((m, i) => (
                  <li key={`${m.provider}-${m.accountNumber}-${i}`}>
                    <MethodCard method={m} />
                  </li>
                ))}
              </ul>
            ) : (
              <p className="px-5 text-ui-muted">
                El local no tiene cuentas activas ahora. Paga en la caja con tu número de pedido.
              </p>
            )}

            {transfer && (
              <div className="mx-5 mt-4 flex items-center justify-between gap-3 rounded-ui-lg bg-ui-subtle p-4">
                <div className="min-w-0">
                  <p className="text-sm text-ui-muted">En la descripción escribe:</p>
                  <p className="font-bold select-all">{transfer.reference}</p>
                </div>
                <CopyButton value={transfer.reference} label={`Copiar “${transfer.reference}”`} />
              </div>
            )}

            <div className="flex flex-col gap-3 p-5">
              {panel.atCounter ? (
                <AtCounter />
              ) : (
                <>
                  <ol className="flex flex-col gap-1 text-ui-muted">
                    <li>1. Copia el número y abre la app de tu banco.</li>
                    <li>2. Transfiere {formatCOP(totalCents)} y vuelve aquí.</li>
                    <li>3. Toca “Ya pagué”.</li>
                  </ol>
                  <Button size="lg" fullWidth onClick={() => onClaim("first")}>
                    Ya pagué
                  </Button>
                </>
              )}
            </div>
          </Card>
        </section>
      );
  }
}

/** Ya no le quedan "Ya pagué" (claimsLeft = 0): lo resuelve en la caja. */
function AtCounter() {
  return (
    <Notice tone="info" title={AT_COUNTER_TEXT}>
      Muestra tu número de pedido y el comprobante de tu transferencia.
    </Notice>
  );
}

function PendingTitle() {
  return (
    <h2 id="pay-h" className="font-ui-title text-lg font-bold">
      Pendiente de pago
    </h2>
  );
}

/** "Transfiere $45.000" con Copiar (copia "45000", listo para la app del banco). */
export function AmountRow({ totalCents, className }: { totalCents: number; className?: string }) {
  return (
    <div className={`flex items-center justify-between gap-3 ${className ?? ""}`}>
      <div className="min-w-0 text-left">
        <p className="text-sm text-ui-muted">Transfiere</p>
        <p className="text-3xl font-bold tabular-nums select-all">{formatCOP(totalCents)}</p>
      </div>
      <CopyButton value={amountToCopy(totalCents)} label="Copiar el valor" />
    </div>
  );
}

function MethodCard({ method: m }: { method: TransferMethod }) {
  const qr = imageURL(m.qrImageKey);
  const bank = providerName(m.provider);
  return (
    <div className="rounded-ui-lg border border-ui-border p-4">
      <div className="flex items-baseline justify-between gap-2">
        <p className="font-bold">{bank}</p>
        <p className="text-sm text-ui-muted">{accountTypeText(m.accountType)}</p>
      </div>
      <div className="mt-2 flex items-center justify-between gap-3">
        <p className="min-w-0 text-lg font-bold [overflow-wrap:anywhere] tabular-nums select-all">
          {displayAccountNumber(m.accountType, m.accountNumber)}
        </p>
        <CopyButton value={m.accountNumber} label={`Copiar el número de ${bank}`} />
      </div>
      <p className="mt-1 text-sm text-ui-muted">A nombre de {m.holderName}</p>
      {m.note && <p className="mt-2 text-sm">{m.note}</p>}
      {qr && (
        <details className="group mt-3">
          <summary className="flex min-h-11 cursor-pointer list-none items-center gap-1.5 text-sm font-semibold underline underline-offset-4">
            Ver código QR
            <span aria-hidden className="transition-transform group-open:rotate-180">
              ▾
            </span>
          </summary>
          <div className="mt-2 flex flex-col items-center gap-2">
            <div className="relative size-48 overflow-hidden rounded-ui bg-white">
              <Image src={qr} alt={`Código QR de ${bank}`} fill sizes="192px" className="object-contain" />
            </div>
            <p className="text-center text-sm text-ui-muted text-pretty">
              Descárgalo y ábrelo desde tu app del banco, o muéstralo en otro celular.
            </p>
            <a
              href={qr}
              download={`qr-${m.provider}.${qr.split(".").pop() ?? "png"}`}
              className="inline-flex min-h-11 items-center rounded-ui border border-ui-field px-4 font-semibold hover:bg-ui-subtle"
            >
              Descargar
            </a>
          </div>
        </details>
      )}
    </div>
  );
}
