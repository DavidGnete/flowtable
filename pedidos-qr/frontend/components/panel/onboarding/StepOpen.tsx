"use client";

import Link from "next/link";
import { useState, type ReactNode } from "react";

import { buttonClasses, Card, cx, Notice, Switch } from "@/components/ui";
import { CheckIcon } from "@/components/ui/icons";
import { updateStore } from "@/lib/panel/api";
import { errorText } from "@/lib/panel/errors";
import { notifyStoreChanged } from "@/lib/panel/events";

import { ExternalIcon, ReceiptIcon } from "../icons";
import { qrKey, useQRImages } from "../use-qr-images";
import type { StepProps } from "./OnboardingGuide";

export function StepOpen({ slug, setup, update }: StepProps) {
  const { store } = setup;
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Para probar: el QR de todo el local o, si no está, el primero activo.
  const active = setup.points.filter((p) => p.isActive);
  const point = active.find((p) => p.kind === "storefront") ?? active[0];
  const images = useQRImages(slug, point ? [point] : []);
  const img = point ? images[qrKey(point)] : undefined;

  async function toggle(isOpen: boolean) {
    setBusy(true);
    setError(null);
    try {
      const saved = await updateStore(slug, { isOpen });
      update((s) => ({ ...s, store: saved }));
      notifyStoreChanged();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <ol className="flex flex-col gap-4">
      <Task n={1} title="Abre tu local" done={store.isOpen}>
        <Switch
          size="lg"
          label="Local abierto"
          checked={store.isOpen}
          onChange={(v) => void toggle(v)}
          disabled={busy}
          stateLabels={["Abierto", "Cerrado"]}
          description={
            store.isOpen
              ? "Tus clientes ya pueden pedir. Ciérralo al terminar el día."
              : "Mientras esté cerrado, tus clientes ven el catálogo pero no pueden pedir."
          }
        />
        {error && <Notice tone="error" title={error} className="mt-4" />}

        <div className="mt-6 border-t border-ui-border pt-5">
          <h3 className="font-semibold">¿Cómo te pagan?</h3>
          <p className="mt-1 text-ui-muted">
            {store.acceptsTransfer
              ? "En la caja y por transferencia. Puedes cambiar tus cuentas en Ajustes."
              : "Ya puedes cobrar en la caja. ¿También recibes transferencias por Bancolombia, Nequi o Nu? Agrega tu cuenta en Ajustes."}
          </p>
          <Link
            href={`/panel/${slug}/ajustes#pagos`}
            className={buttonClasses({ variant: "secondary", className: "mt-3" })}
          >
            {store.acceptsTransfer ? "Ver cómo te pagan" : "Agregar transferencia"}
          </Link>
        </div>
      </Task>

      <Task n={2} title="Haz un pedido de prueba">
        {point ? (
          <div className="flex flex-col gap-5 sm:flex-row sm:items-center">
            <div className="grid shrink-0 place-items-center self-center rounded-ui-lg bg-ui-subtle p-4">
              {img ? (
                // eslint-disable-next-line @next/next/no-img-element -- blob: local, no se optimiza
                <img
                  src={img}
                  alt={`Código QR de ${point.label}`}
                  width={176}
                  height={176}
                  className="size-44 rounded-ui bg-white p-2"
                />
              ) : (
                <div className="grid size-44 place-items-center text-sm text-ui-muted">Cargando QR…</div>
              )}
            </div>
            <div className="flex flex-col gap-3">
              <p>
                Escanea este QR con la cámara de tu celular, pide algo y elige <strong>Pagar en caja</strong>.
              </p>
              <p className="text-sm text-ui-muted">
                Es el QR de “{point.label}”. Si tu celular no lo abre, pruébalo en este computador.
              </p>
              <a
                href={point.url}
                target="_blank"
                rel="noreferrer"
                className={buttonClasses({ variant: "secondary", className: "self-start" })}
              >
                <ExternalIcon width={16} height={16} />
                Abrir el catálogo aquí
              </a>
            </div>
          </div>
        ) : (
          <p className="text-ui-muted">
            No tienes QR activos.{" "}
            <Link href={`/panel/${slug}/qr`} className="font-semibold text-ui-text underline">
              Actívalos en Puntos QR
            </Link>
            .
          </p>
        )}
      </Task>

      <Task n={3} title="Recibe el pedido en Caja">
        <p className="text-ui-muted">
          En Caja toca “Activar sonido y empezar turno” para oír cuando llega un pedido. Cobra, y márcalo hasta entregarlo: tu
          cliente ve cada cambio en su celular.
        </p>
        <Link
          href={`/panel/${slug}/caja`}
          className={buttonClasses({ size: "lg", className: "mt-4 self-start" })}
        >
          <ReceiptIcon />
          Ir a Caja
        </Link>
      </Task>
    </ol>
  );
}

function Task({ n, title, done, children }: { n: number; title: string; done?: boolean; children: ReactNode }) {
  return (
    <Card as="li" padding="lg" className="flex flex-col">
      <div className="mb-4 flex items-center gap-3">
        <span
          aria-hidden
          className={cx(
            "grid size-8 shrink-0 place-items-center rounded-full text-sm font-bold",
            done ? "bg-ui-accent text-ui-on-accent" : "bg-ui-subtle text-ui-text",
          )}
        >
          {done ? <CheckIcon width={16} height={16} /> : n}
        </span>
        <h2 className="font-ui-title text-lg font-bold">{title}</h2>
      </div>
      {children}
    </Card>
  );
}
