import type { Metadata } from "next";
import Link from "next/link";
import { redirect } from "next/navigation";
import { connection } from "next/server";

import { SiteHeader } from "@/components/plataforma/basics";
import { TITLE_FONT } from "@/components/plataforma/fonts";
import { HeroIllustration } from "@/components/plataforma/illustrations";
import { RegionSearch } from "@/components/plataforma/RegionSearch";
import { getRegions } from "@/lib/plataforma/api.server";
import { searchRegions, toSuggestions } from "@/lib/plataforma/search";
import { listJoin, pageMetadata, titles } from "@/lib/plataforma/seo";

// Inicio: buscador de ciudades y pueblos y "Descubrir" (estructura inspirada
// en la página de eventos de Luma, sin su marca ni sus textos).
// Se arma en cada petición: depende de la API y de ?q=.
export const instant = false;

const DESCRIPTION =
  "Eventos, restaurantes, hoteles y sitios turísticos de las ciudades y pueblos de Colombia. Busca tu ciudad y descubre qué hacer hoy.";

export async function generateMetadata(): Promise<Metadata> {
  await connection();
  return pageMetadata({ title: titles.home(), description: DESCRIPTION, path: "/" });
}

export default async function HomePage({ searchParams }: PageProps<"/">) {
  const { q } = await searchParams;
  const query = typeof q === "string" ? q.slice(0, 80) : "";

  const res = await getRegions();
  const regions = res.kind === "ok" ? res.data : { cities: [], departments: [] };
  const suggestions = toSuggestions(regions);

  // Sin JavaScript, el formulario llega aquí con ?q=: se va a la primera coincidencia.
  const match = query.trim() ? searchRegions(query, suggestions, 1)[0] : undefined;
  if (match) redirect(`/${match.slug}`);

  return (
    <>
      <SiteHeader />
      <main className="mx-auto grid w-full grid-cols-1 max-w-6xl flex-1 items-center gap-8 px-5 pt-4 pb-12 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)] md:gap-12 md:pt-10">
        <div className="flex flex-col gap-6">
          <h1 className={`${TITLE_FONT} m-0 text-[42px] leading-[1.02] font-extrabold tracking-[-0.5px] md:text-[60px]`}>
            Lo que pasa en tu ciudad y en tu pueblo
          </h1>
          <p className="m-0 max-w-xl text-lg leading-normal text-[#44534D]">
            Eventos, restaurantes, hoteles y sitios para visitar, contados por la gente de cada lugar. Busca una
            ciudad o descubre lo que ya está publicado.
          </p>

          <RegionSearch regions={suggestions} initialQuery={query} />

          {query.trim() && !match ? (
            <p role="status" className="m-0 rounded-[14px] bg-[#FFF6D6] p-4 text-base">
              Todavía no encontramos “{query}”.{" "}
              {regions.cities.length > 0
                ? `Por ahora puedes ver ${listJoin(regions.cities.map((c) => c.name))}.`
                : "Muy pronto llegan las primeras ciudades."}
            </p>
          ) : null}

          <div className="flex flex-col gap-3 sm:flex-row">
            <Link
              href="/descubrir#eventos"
              className="flex min-h-[58px] flex-1 items-center justify-center rounded-[14px] bg-[#0B5D4B] px-5 text-lg font-bold text-white no-underline"
            >
              Descubrir eventos
            </Link>
            <Link
              href="/descubrir#lugares"
              className="flex min-h-[58px] flex-1 items-center justify-center rounded-[14px] bg-[#E3EEE8] px-5 text-lg font-bold text-[#17231F] no-underline"
            >
              Descubrir lugares
            </Link>
          </div>

          {regions.cities.length > 0 ? (
            <nav aria-label="Ciudades y pueblos publicados" className="flex flex-col gap-2">
              <p className="m-0 text-base text-[#44534D]">Ciudades y pueblos publicados</p>
              <ul className="m-0 flex list-none flex-wrap gap-2 p-0">
                {regions.cities.map((c) => (
                  <li key={c.slug}>
                    <Link
                      href={`/${c.slug}`}
                      className="inline-flex min-h-11 items-center rounded-full bg-[#E3EEE8] px-4 text-base font-bold text-[#17231F] no-underline hover:bg-[#D2E3DA]"
                    >
                      {c.name}
                    </Link>
                  </li>
                ))}
              </ul>
            </nav>
          ) : null}
        </div>

        <HeroIllustration className="block aspect-4/3 w-full rounded-[18px]" />
      </main>
    </>
  );
}
