// /{ciudad}/{pathSegment}: lugares de un tipo en una ciudad, paginados.

import { notFound } from "next/navigation";

import { JsonLd } from "@/components/plataforma/basics";
import { PlaceRow } from "@/components/plataforma/cards";
import { CityHeader, Pager } from "@/components/plataforma/city";
import { TITLE_FONT } from "@/components/plataforma/fonts";
import { CityMap } from "@/components/plataforma/maps";
import { getCityPlaces } from "@/lib/plataforma/api.server";
import { breadcrumbJsonLd } from "@/lib/plataforma/seo";
import type { CityRegion } from "@/lib/plataforma/types";

import { PAGE_SIZE } from "../data";

export async function loadCategory(city: string, segment: string, page: number) {
  const res = await getCityPlaces(city, { type: segment, limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE });
  if (res.kind === "not_found") notFound();
  const pages = Math.max(1, Math.ceil(res.data.total / PAGE_SIZE));
  if (page > pages) notFound();
  return { ...res.data, pages };
}

export async function CategoryView({
  region,
  type,
  page,
}: {
  region: CityRegion;
  type: CityRegion["placeTypes"][number];
  page: number;
}) {
  const { city } = region;
  const { places, pages } = await loadCategory(city.slug, type.pathSegment, page);
  const path = `/${city.slug}/${type.pathSegment}`;

  return (
    <>
      <CityHeader region={region} active={type.pathSegment} isTitle={false} showSummary={false} />
      <JsonLd
        data={breadcrumbJsonLd([
          { name: city.name, path: `/${city.slug}` },
          { name: type.namePlural, path },
        ])}
      />
      <main className="mx-auto grid w-full grid-cols-1 max-w-6xl gap-10 px-5 pt-7 pb-16 lg:grid-cols-[minmax(0,1fr)_400px] lg:items-start">
        <div className="flex flex-col gap-6">
          <h1 className={`${TITLE_FONT} m-0 text-[26px] font-bold`}>
            {type.namePlural} en {city.name}
          </h1>
          {places.length > 0 ? (
            <ul className="m-0 flex list-none flex-col gap-[18px] p-0">
              {places.map((p) => (
                <li key={p.slug}>
                  <PlaceRow place={p} />
                </li>
              ))}
            </ul>
          ) : (
            <p className="m-0 rounded-[14px] bg-[#E3EEE8] p-4 text-base">
              Todavía no hay {type.namePlural.toLowerCase()} publicados en {city.name}.
            </p>
          )}
          <Pager basePath={path} page={page} pages={pages} />
        </div>
        <div className="lg:sticky lg:top-6">
          <CityMap
            cityName={city.name}
            items={places.map((p) => ({
              key: p.slug,
              name: p.name,
              href: `/${city.slug}/${p.slug}`,
              color: p.color,
              lat: p.lat,
              lng: p.lng,
            }))}
          />
        </div>
      </main>
    </>
  );
}
