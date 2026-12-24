"use client";

import Link from "next/link";

import { Button, buttonClasses, EmptyState, PageHeader } from "@/components/ui";
import { getStore, listPoints } from "@/lib/panel/api";
import { useResource } from "@/lib/panel/use-resource";

import { LoadError, Loading } from "./feedback";
import { PrinterIcon, QrIcon } from "./icons";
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

  const back = { href: `/panel/${slug}/qr`, label: "Puntos QR" };

  return (
    <div>
      <style>{printCSS}</style>
      <PageHeader
        className="print:hidden"
        back={back}
        title={only ? "Imprimir este QR" : "Imprimir tus QR"}
        description="Consejo: en el diálogo de impresión puedes elegir “Guardar como PDF”."
        actions={
          points.length > 0 ? (
            <Button size="lg" disabled={!ready} loading={!ready} onClick={() => window.print()}>
              {ready && <PrinterIcon />}
              {ready ? "Imprimir" : "Preparando los QR…"}
            </Button>
          ) : undefined
        }
      />

      {points.length === 0 ? (
        <EmptyState
          icon={<QrIcon />}
          title="No hay QR activos para imprimir"
          description="Activa o crea tus QR en Puntos QR y vuelve aquí."
          action={
            <Link href={back.href} className={buttonClasses()}>
              Ir a Puntos QR
            </Link>
          }
        />
      ) : (
        <ul className="grid grid-cols-1 gap-5 sm:grid-cols-2 print:grid-cols-2 print:gap-6">
          {points.map((p) => {
            const img = images[qrKey(p)];
            return (
              <li
                key={p.id}
                className="flex break-inside-avoid flex-col items-center gap-3 rounded-ui-lg border border-dashed border-ui-field bg-white p-8 text-center text-black print:border-black"
              >
                <p className="text-lg font-semibold">{data.data?.store.name}</p>
                {img ? (
                  // eslint-disable-next-line @next/next/no-img-element -- blob: local, no se optimiza
                  <img src={img} alt={`Código QR de ${p.label}`} width={240} height={240} className="size-60" />
                ) : (
                  <div className="size-60 bg-ui-subtle" />
                )}
                <p className="text-4xl font-bold tracking-tight">{p.label}</p>
                <p className="max-w-64 text-balance">Escanea con la cámara de tu celular para ver el catálogo y pedir.</p>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
