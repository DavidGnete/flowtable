// Cabecera de una ciudad (docs/diseno/1-medellin.png): ilustración de portada,
// nombre, "Cambiar ciudad", resumen y filtros. Los filtros son enlaces a las
// páginas de categoría (contracts.md N1.4), no botones.

import Link from "next/link";

import type { CityRegion } from "@/lib/plataforma/types";

import { PlacePhoto, SiteHeader } from "./basics";
import { TITLE_FONT } from "./fonts";

export type CityFilter = "all" | "events" | string; // string = pathSegment del tipo

export function FilterNav({
  city,
  placeTypes,
  eventCount,
  active,
}: {
  city: string;
  placeTypes: CityRegion["placeTypes"];
  eventCount: number;
  active: CityFilter;
}) {
  const filters = [
    { key: "all", label: "Todo", href: `/${city}` },
    ...placeTypes
      .filter((t) => t.count > 0)
      .map((t) => ({ key: t.pathSegment, label: t.namePlural, href: `/${city}/${t.pathSegment}` })),
    ...(eventCount > 0 ? [{ key: "events", label: "Eventos", href: `/${city}/eventos` }] : []),
  ];
  return (
    <nav aria-label="Qué quieres ver">
      <ul className="m-0 flex list-none flex-wrap gap-2 p-0">
        {filters.map((f) => {
          const isActive = f.key === active;
          return (
            <li key={f.key}>
              <Link
                href={f.href}
                aria-current={isActive ? "page" : undefined}
                className={`inline-flex min-h-11 items-center rounded-full px-4 text-base font-bold no-underline ${
                  isActive ? "bg-[#17231F] text-white" : "bg-[#E3EEE8] text-[#17231F] hover:bg-[#D2E3DA]"
                }`}
              >
                {f.label}
              </Link>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}

export function CityHeader({
  region,
  active,
  isTitle = true,
  showSummary = true,
}: {
  region: CityRegion;
  active: CityFilter;
  /** En la ciudad, su nombre es el h1; en una categoría, el h1 va abajo. */
  isTitle?: boolean;
  showSummary?: boolean;
}) {
  const { city } = region;
  const Name = isTitle ? "h1" : "p";
  return (
    <>
      <SiteHeader />
      <div className="mx-auto w-full max-w-6xl md:px-5">
        <PlacePhoto
          photo={city.coverKey ? { key: city.coverKey, alt: "" } : null}
          fallback="#BFE0EA"
          eager
          className="aspect-390/250 w-full md:aspect-auto md:h-[300px] md:rounded-[18px]"
        />
      </div>
      <div className="mx-auto flex w-full max-w-6xl flex-col gap-[22px] px-5 pt-6">
        <div className="flex items-end justify-between gap-3">
          <Name className={`${TITLE_FONT} m-0 text-[46px] leading-none font-extrabold tracking-[-0.5px]`}>
            {city.name}
          </Name>
          <Link href="/descubrir" className="inline-flex min-h-11 shrink-0 items-end text-base text-[#0B5D4B] underline underline-offset-4">
            Cambiar ciudad
          </Link>
        </div>
        {showSummary && city.summary ? <p className="m-0 max-w-3xl text-[17px] leading-normal">{city.summary}</p> : null}
        <FilterNav city={city.slug} placeTypes={region.placeTypes} eventCount={region.eventCount} active={active} />
      </div>
    </>
  );
}

/** Enlaces "Anterior" y "Siguiente" de una lista paginada (?pagina=N). */
export function Pager({ basePath, page, pages }: { basePath: string; page: number; pages: number }) {
  if (pages <= 1) return null;
  const href = (n: number) => (n <= 1 ? basePath : `${basePath}?pagina=${n}`);
  return (
    <nav aria-label="Páginas" className="flex items-center justify-between gap-3 text-base">
      {page > 1 ? (
        <Link href={href(page - 1)} rel="prev" className="inline-flex min-h-11 items-center font-bold text-[#0B5D4B] underline">
          Anterior
        </Link>
      ) : (
        <span />
      )}
      <span className="text-[#44534D]">
        Página {page} de {pages}
      </span>
      {page < pages ? (
        <Link href={href(page + 1)} rel="next" className="inline-flex min-h-11 items-center font-bold text-[#0B5D4B] underline">
          Siguiente
        </Link>
      ) : (
        <span />
      )}
    </nav>
  );
}
