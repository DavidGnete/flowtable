"use client";

import Link from "next/link";

import { getStore, listPoints } from "@/lib/panel/api";
import { useResource } from "@/lib/panel/use-resource";

import { Button, LoadError, Loading } from "./ui";
import { qrKey, useQRImages } from "./use-qr-images";

// Página de impresión: un QR por tarjeta con su etiqueta. "Imprimir" abre el
// diálogo del navegador, que también deja guardar como PDF.
const printCSS = `
@page { size: A4; margin: 10mm; }
@media print {
  html, body { background: #ffffff !important; }
}
`;

export function PrintScreen({ slug, only }: { slug: string; only: string | null }) {
  const data = useResource(`print:${slug}:${only ?? ""}`, async () => {
    const [store, points] = await Promise.all([getStore(slug), listPoints(slug)]);
    return { store, points: points.filter((p) => p.isActive && (only === null || p.id === only)) };
  });
  const points = data.data?.points ?? [];
  const images = useQRImages(slug, points);
  const ready = points.length > 0 && points.every((p) => images[qrKey(p)]);

  if (data.error && !data.data) return <LoadError message={data.error} onRetry={data.reload} />;
  if (!data.data) return <Loading />;

  return (
    <div>
      <style>{printCSS}</style>
      <div className="mb-6 flex flex-wrap items-center gap-3 print:hidden">
        <Link href={`/panel/${slug}/qr`} className="inline-flex min-h-11 items-center underline">
          ← Volver a Puntos QR
        </Link>
        <Button variant="primary" disabled={!ready} onClick={() => window.print()} className="min-h-12 px-6 text-lg">
          {ready ? "Imprimir" : "Preparando los QR…"}
        </Button>
        <p className="w-full text-p-muted">
          Consejo: en el diálogo de impresión puedes elegir &quot;Guardar como PDF&quot;.
        </p>
      </div>

      {points.length === 0 ? (
        <p className="text-p-muted">No hay QR activos para imprimir.</p>
      ) : (
        <ul className="grid grid-cols-1 gap-4 sm:grid-cols-2 print:grid-cols-2 print:gap-6">
          {points.map((p) => {
            const img = images[qrKey(p)];
            return (
              <li
                key={p.id}
                className="flex break-inside-avoid flex-col items-center gap-2 rounded-xl border-2 border-dashed border-p-border bg-p-surface p-6 text-center text-black print:border-black"
              >
                <p className="text-lg font-semibold">{data.data?.store.name}</p>
                {img ? (
                  // eslint-disable-next-line @next/next/no-img-element -- blob: local, no se optimiza
                  <img src={img} alt={`Código QR de ${p.label}`} width={240} height={240} className="size-60" />
                ) : (
                  <div className="size-60 bg-p-background" />
                )}
                <p className="text-4xl font-black">{p.label}</p>
                <p>Escanea con la cámara de tu celular para ver el catálogo y pedir.</p>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
