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
      className={`${themeFontVariables} font-t-body min-h-dvh bg-t-background text-t-text`}
    >
      <CatalogView qrToken={token} catalog={catalog} />
    </div>
  );
}

function CatalogSkeleton() {
  return (
    <div aria-busy="true" className="mx-auto min-h-dvh max-w-3xl bg-[#f3f4f5] px-4 pt-6">
      <span className="sr-only">Cargando catálogo…</span>
      <div className="h-8 w-2/3 animate-pulse rounded bg-[#e2e5e8]" />
      <div className="mt-3 h-5 w-1/3 animate-pulse rounded bg-[#e2e5e8]" />
      <div className="mt-8 grid grid-cols-2 gap-3">
        {Array.from({ length: 4 }, (_, i) => (
          <div key={i} className="aspect-[3/4] animate-pulse rounded-lg bg-[#e2e5e8]" />
        ))}
      </div>
    </div>
  );
}
