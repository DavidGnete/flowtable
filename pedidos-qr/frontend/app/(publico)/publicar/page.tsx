import type { Metadata } from "next";
import { connection } from "next/server";
import { Suspense } from "react";

import { PublishLoader } from "@/components/editor/PublishScreen";
import { getRegion, getRegions } from "@/lib/plataforma/api.server";
import { platformName } from "@/lib/plataforma/config";
import type { CityCard, PlaceType } from "@/lib/plataforma/types";

// /publicar (contracts.md N2.6, imagen 5): crear un lugar o un evento. Las
// ciudades y los tipos de lugar salen de la API pública; lo de la persona se
// pide desde el navegador a /api/me (lleva la cookie de la persona de prueba).
export const instant = false;

export const metadata: Metadata = {
  title: `Publica tu lugar o tu evento · ${platformName()}`,
  robots: { index: false, follow: false },
};

async function loadOptions(): Promise<{ cities: CityCard[]; placeTypes: PlaceType[] }> {
  await connection();
  const regions = await getRegions();
  const cities = regions.kind === "ok" ? regions.data.cities : [];
  // Los tipos son los mismos en todas las ciudades: salen de la primera.
  let placeTypes: PlaceType[] = [];
  if (cities[0]) {
    const region = await getRegion(cities[0].slug);
    if (region.kind === "ok" && region.data.kind === "city") {
      placeTypes = region.data.placeTypes.map((t) => ({
        slug: t.slug,
        name: t.name,
        namePlural: t.namePlural,
        pathSegment: t.pathSegment,
        schemaType: t.schemaType,
      }));
    }
  }
  return { cities, placeTypes };
}

async function Publish() {
  const options = await loadOptions();
  return (
    <Suspense fallback={<p className="m-0 px-5 py-10 text-lg">Cargando…</p>}>
      <PublishLoader {...options} />
    </Suspense>
  );
}

export default function PublishPage() {
  return (
    <>
      {/* La barra de persona de prueba la monta app/(publico)/layout.tsx. */}
      <Suspense fallback={<p className="m-0 px-5 py-10 text-lg">Cargando…</p>}>
        <Publish />
      </Suspense>
    </>
  );
}
