"use client";

import Link from "next/link";
import { useState, type ReactNode } from "react";

import { buttonClasses, Card, Notice, PageHeader, Switch } from "@/components/ui";
import { getCatalog, getStore, listPoints, updateStore } from "@/lib/panel/api";
import { errorText } from "@/lib/panel/errors";
import { notifyStoreChanged } from "@/lib/panel/events";
import { useResource } from "@/lib/panel/use-resource";

import { LoadError, Loading } from "./feedback";
import { ExternalIcon, ListIcon, PaletteIcon, QrIcon, ReceiptIcon, SettingsIcon } from "./icons";
import { SetupCard } from "./onboarding/SetupCard";
import { panelLinks } from "./PanelNav";

const shortcuts: Record<string, { hint: string; icon: ReactNode }> = {
  Caja: { hint: "Recibe y atiende los pedidos", icon: <ReceiptIcon /> },
  Catálogo: { hint: "Productos, fotos y precios", icon: <ListIcon /> },
  "Puntos QR": { hint: "Crea e imprime tus QR", icon: <QrIcon /> },
  Diseño: { hint: "Colores y cómo se ve", icon: <PaletteIcon /> },
  Ajustes: { hint: "Nombre, propina e impuesto", icon: <SettingsIcon /> },
};

function plural(n: number, one: string, many: string) {
  return `${n} ${n === 1 ? one : many}`;
}

export function HomeScreen({ slug }: { slug: string }) {
  const store = useResource(`store:${slug}`, () => getStore(slug));
  const counts = useResource(`counts:${slug}`, async () => {
    const [cats, points] = await Promise.all([getCatalog(slug), listPoints(slug)]);
    return {
      products: cats.reduce((n, c) => n + c.products.length, 0),
      // Cuenta también el QR general del local: es el que se ve en Puntos QR.
      points: points.filter((p) => p.isActive).length,
      storefrontUrl: points.find((p) => p.isActive && p.kind === "storefront")?.url ?? null,
    };
  });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  if (store.error && !store.data) return <LoadError message={store.error} onRetry={store.reload} />;
  if (!store.data) return <Loading />;
  const s = store.data;

  async function toggleOpen(next: boolean) {
    setBusy(true);
    setError(null);
    try {
      const updated = await updateStore(slug, { isOpen: next });
      store.setData(() => updated);
      notifyStoreChanged();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  const stat: Record<string, string | undefined> = counts.data
    ? {
        Catálogo: plural(counts.data.products, "producto", "productos"),
        "Puntos QR": plural(counts.data.points, "QR", "QR"),
      }
    : {};

  return (
    <div className="flex flex-col gap-8">
      <PageHeader
        className="pb-0"
        eyebrow="Inicio"
        title={s.name}
        actions={
          counts.data?.storefrontUrl ? (
            <a
              href={counts.data.storefrontUrl}
              target="_blank"
              rel="noreferrer"
              className={buttonClasses({ variant: "secondary" })}
            >
              Ver mi catálogo
              <ExternalIcon width={16} height={16} />
            </a>
          ) : undefined
        }
      />

      <SetupCard slug={slug} />

      <Card as="section" padding="lg" aria-label="Estado del local">
        <Switch
          size="lg"
          label="Local abierto"
          checked={s.isOpen}
          onChange={(v) => void toggleOpen(v)}
          disabled={busy}
          stateLabels={["Abierto", "Cerrado"]}
          description={
            s.isOpen
              ? "Tus clientes pueden pedir desde los QR. Cierra al terminar el día."
              : "Tus clientes ven el catálogo, pero no pueden pedir. Abre cuando estés listo para atender."
          }
        />
        {error && <Notice tone="error" title={error} className="mt-4" />}
      </Card>

      <nav aria-label="Accesos">
        <ul className="grid grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-3">
          {panelLinks(slug)
            .slice(1)
            .map((l) => (
              <li key={l.href}>
                <Link
                  href={l.href}
                  className="group flex h-full min-h-28 flex-col gap-3 rounded-ui-lg border border-ui-border bg-ui-surface p-4 shadow-ui transition-colors hover:border-ui-field sm:min-h-32 sm:gap-4 sm:p-5"
                >
                  <span
                    aria-hidden
                    className="grid size-10 place-items-center rounded-full bg-ui-subtle text-ui-text"
                  >
                    {shortcuts[l.label]?.icon}
                  </span>
                  <span>
                    <span className="block font-ui-title text-lg font-bold">{l.label}</span>
                    <span className="text-sm text-ui-muted sm:text-base">
                      {stat[l.label] ?? shortcuts[l.label]?.hint}
                    </span>
                  </span>
                </Link>
              </li>
            ))}
        </ul>
      </nav>
    </div>
  );
}
