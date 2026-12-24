"use client";

import Link from "next/link";
import { useState } from "react";

import { getCatalog, getStore, listPoints, updateStore } from "@/lib/panel/api";
import { errorText } from "@/lib/panel/errors";
import { notifyStoreChanged } from "@/lib/panel/events";
import { useResource } from "@/lib/panel/use-resource";

import { panelLinks } from "./PanelNav";
import { Card, LoadError, Loading, Notice, Toggle } from "./ui";

const hints: Record<string, string> = {
  Caja: "Recibe y atiende los pedidos",
  Catálogo: "Productos, fotos y precios",
  "Puntos QR": "Crea e imprime tus QR",
  Diseño: "Colores y cómo se ve",
  Ajustes: "Nombre, propina e impuesto",
};

export function HomeScreen({ slug }: { slug: string }) {
  const store = useResource(`store:${slug}`, () => getStore(slug));
  const counts = useResource(`counts:${slug}`, async () => {
    const [cats, points] = await Promise.all([getCatalog(slug), listPoints(slug)]);
    return {
      products: cats.reduce((n, c) => n + c.products.length, 0),
      points: points.filter((p) => p.isActive && p.kind !== "storefront").length,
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

  const todo: { text: string; href: string; action: string }[] = [];
  if (counts.data) {
    if (counts.data.products === 0) {
      todo.push({ text: "Aún no tienes productos.", href: `/panel/${slug}/catalogo`, action: "Agregar productos" });
    }
    if (counts.data.points === 0) {
      todo.push({
        text: "Aún no tienes QR de mesas, barra o mostrador. Ya tienes uno para todo el local.",
        href: `/panel/${slug}/qr`,
        action: "Crear QR",
      });
    }
  }
  if (!s.isOpen) {
    todo.push({
      text: "Tu local está cerrado: tus clientes ven el catálogo, pero no pueden pedir.",
      href: "#abrir",
      action: "Abrir el local",
    });
  }

  return (
    <div className="flex flex-col gap-6">
      <h1 className="text-3xl font-bold">{s.name}</h1>

      <Card className="flex flex-col items-start gap-3">
        <h2 id="abrir" className="text-xl font-bold">
          ¿Estás recibiendo pedidos?
        </h2>
        <Toggle
          big
          checked={s.isOpen}
          onChange={toggleOpen}
          disabled={busy}
          label="Local abierto"
          onText="Abierto: recibiendo pedidos"
          offText="Cerrado: no recibe pedidos"
        />
        <p className="text-p-muted">
          {s.isOpen
            ? "Tus clientes pueden pedir desde los QR. Cierra al terminar el día."
            : "Toca para abrir cuando estés listo para atender."}
        </p>
        {error && <Notice tone="error">{error}</Notice>}
      </Card>

      {todo.length > 0 && (
        <Card>
          <h2 className="mb-3 text-xl font-bold">Lo que te falta</h2>
          <ul className="flex flex-col gap-3">
            {todo.map((t) => (
              <li key={t.text} className="flex flex-wrap items-center justify-between gap-2">
                <span>{t.text}</span>
                {t.href.startsWith("#") ? null : (
                  <Link
                    href={t.href}
                    className="inline-flex min-h-11 items-center rounded-lg border-2 border-p-action px-4 font-semibold"
                  >
                    {t.action}
                  </Link>
                )}
              </li>
            ))}
          </ul>
        </Card>
      )}

      <nav aria-label="Accesos">
        <ul className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {panelLinks(slug)
            .slice(1)
            .map((l) => (
              <li key={l.href}>
                <Link
                  href={l.href}
                  className="flex min-h-24 flex-col justify-center rounded-xl border-2 border-p-border bg-p-surface px-5 py-4"
                >
                  <span className="text-xl font-bold">{l.label}</span>
                  <span className="text-p-muted">{hints[l.label]}</span>
                </Link>
              </li>
            ))}
        </ul>
      </nav>
    </div>
  );
}
