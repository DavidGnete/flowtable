import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";

import { CatalogView } from "@/components/catalog/CatalogView";
import { getCatalog } from "@/lib/catalog/api.server";
import { themeFontVariables } from "@/lib/fonts";
import { themeStyle } from "@/lib/theme/style";

export const metadata: Metadata = {
  title: "Catálogo",
  // Los QR son de cada local: no deben aparecer en buscadores.
  robots: { index: false, follow: false },
};

export default function CatalogPage({ params }: PageProps<"/m/[token]">) {
  // El catálogo cambia en cada visita (agotados, abierto/cerrado): se pide
  // por petición y llega por streaming detrás del esqueleto de carga.
  return (
    <Suspense fallback={<CatalogSkeleton />}>
      <Catalog params={params} />
    </Suspense>
  );
}

async function Catalog({ params }: { params: PageProps<"/m/[token]">["params"] }) {
  const { token } = await params;
  const result = await getCatalog(token);
  if (result.kind === "not_found") notFound();

  const { catalog } = result;
  return (
    // El tema se aplica en el servidor como variables CSS: sin parpadeo.
    <div
      style={themeStyle(catalog.theme)}
      className={`${themeFontVariables} ui-cliente font-t-body min-h-dvh bg-ui-bg text-ui-text`}
    >
      <CatalogView qrToken={token} catalog={catalog} />
    </div>
  );
}

// Aún no sabemos de qué local es: grises neutros con la forma de la carta
// (encabezado, categorías y productos) para que el cambio no salte.
function CatalogSkeleton() {
  return (
    <div aria-busy="true" className="mx-auto min-h-dvh max-w-3xl bg-[#f3f4f5]">
      <span className="sr-only">Cargando catálogo…</span>
      <div className="bg-[#e2e5e8] px-5 pt-10 pb-7">
        <div className="h-3 w-16 rounded bg-[#d3d7db]" />
        <div className="mt-3 h-9 w-2/3 animate-pulse rounded bg-[#d3d7db]" />
      </div>
      <div className="flex gap-2 px-4 py-3">
        {Array.from({ length: 3 }, (_, i) => (
          <div key={i} className="h-11 w-24 animate-pulse rounded-[10px] bg-[#e2e5e8]" />
        ))}
      </div>
      <div className="grid grid-cols-2 gap-3 px-4 pt-6">
        {Array.from({ length: 4 }, (_, i) => (
          <div key={i} className="aspect-3/4 animate-pulse rounded-2xl bg-[#e2e5e8]" />
        ))}
      </div>
    </div>
  );
}
