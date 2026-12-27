import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { JsonLd, SiteHeader } from "@/components/plataforma/basics";
import { CityTile, EventRow, PlaceRow } from "@/components/plataforma/cards";
import { CityHeader } from "@/components/plataforma/city";
import { TITLE_FONT } from "@/components/plataforma/fonts";
import { CityMap, type MapItem } from "@/components/plataforma/maps";
import { getCityEvents, getCityPlaces, requestTime } from "@/lib/plataforma/api.server";
import { cityJsonLd, listJoin, namesSummary, pageMetadata, titles } from "@/lib/plataforma/seo";
import type { CityRegion, DepartmentRegion } from "@/lib/plataforma/types";

import { loadRegion } from "./data";

// /{region}: portada de una ciudad o página de un departamento. Se arma en
// cada petición para que un 404 sea un 404 de verdad (no después de enviar HTML).
export const instant = false;

export async function generateMetadata({ params }: PageProps<"/[region]">): Promise<Metadata> {
  const { region: slug } = await params;
  const region = await loadRegion(slug);

  if (region.kind === "department") {
    const { department, cities } = region;
    return pageMetadata({
      title: titles.department(department.name),
      description:
        department.summary ||
        `Ciudades y pueblos de ${department.name}: ${listJoin(cities.map((c) => c.name))}. Eventos, restaurantes, hoteles y sitios turísticos.`,
      path: `/${department.slug}`,
    });
  }

  const { city, placeTypes, eventCount } = region;
  const types = placeTypes.filter((t) => t.count > 0).map((t) => t.namePlural);
  return pageMetadata({
    title: titles.city(city.name, types, eventCount > 0),
    description:
      city.summary ||
      `Qué hacer en ${city.name}, ${city.department.name}: ${listJoin([
        ...(eventCount > 0 ? ["eventos"] : []),
        ...types.map((t) => t.toLowerCase()),
      ])}.`,
    path: `/${city.slug}`,
    imageKey: city.coverKey,
    imageAlt: `Ilustración de ${city.name}`,
  });
}

export default async function RegionPage({ params }: PageProps<"/[region]">) {
  const { region: slug } = await params;
  const region = await loadRegion(slug);
  return region.kind === "city" ? <CityPage region={region} /> : <DepartmentPage region={region} />;
}

async function CityPage({ region }: { region: CityRegion }) {
  const { city } = region;
  const [eventsRes, placesRes] = await Promise.all([
    region.eventCount > 0 ? getCityEvents(city.slug, { limit: 3 }) : null,
    getCityPlaces(city.slug, { limit: 24 }),
  ]);
  // Si la ciudad existe, sus listas también: un 404 aquí es una carrera con una despublicación.
  if (placesRes.kind === "not_found" || eventsRes?.kind === "not_found") notFound();
  const events = eventsRes?.data.events ?? [];
  const { places, total } = placesRes.data;
  const now = await requestTime();

  const mapItems: MapItem[] = [
    ...places.map((p) => ({ key: `p-${p.slug}`, name: p.name, href: `/${city.slug}/${p.slug}`, color: p.color, lat: p.lat, lng: p.lng })),
  ];
  const typesWithPlaces = region.placeTypes.filter((t) => t.count > 0);

  return (
    <>
      <CityHeader region={region} active="all" />
      <JsonLd data={cityJsonLd(city, [...events.map((e) => ({ name: e.title, slug: e.slug })), ...places])} />
      <main className="mx-auto grid w-full grid-cols-1 max-w-6xl gap-10 px-5 pt-7 pb-16 lg:grid-cols-[minmax(0,1fr)_400px] lg:items-start">
        <div className="flex flex-col gap-5">
          <h2 className="sr-only">Eventos y lugares en {city.name}</h2>
          {events.length + places.length > 0 ? (
            <ul className="m-0 flex list-none flex-col gap-[18px] p-0">
              {events.map((e) => (
                <li key={`e-${e.slug}`}>
                  <EventRow event={e} now={now} />
                </li>
              ))}
              {places.map((p) => (
                <li key={`p-${p.slug}`}>
                  <PlaceRow place={p} />
                </li>
              ))}
            </ul>
          ) : (
            <p className="m-0 rounded-[14px] bg-[#E3EEE8] p-4 text-base">
              Todavía no hay lugares publicados en {city.name}.
            </p>
          )}
          {total > places.length && typesWithPlaces.length > 0 ? (
            <p className="m-0 text-base">
              Mira todos:{" "}
              {typesWithPlaces.map((t, i) => (
                <span key={t.slug}>
                  {i > 0 ? (i === typesWithPlaces.length - 1 ? " y " : ", ") : null}
                  <Link href={`/${city.slug}/${t.pathSegment}`} className="font-bold text-[#0B5D4B] underline">
                    {t.namePlural.toLowerCase()} ({t.count})
                  </Link>
                </span>
              ))}
            </p>
          ) : null}
        </div>
        <div className="lg:sticky lg:top-6">
          <CityMap items={mapItems} cityName={city.name} />
        </div>
      </main>
    </>
  );
}

function DepartmentPage({ region }: { region: DepartmentRegion }) {
  const { department, cities } = region;
  return (
    <>
      <SiteHeader />
      <main className="mx-auto flex w-full max-w-6xl flex-col gap-8 px-5 pt-4 pb-16">
        <div className="flex flex-col gap-3">
          <h1 className={`${TITLE_FONT} m-0 text-[46px] leading-none font-extrabold tracking-[-0.5px]`}>
            {department.name}
          </h1>
          {department.summary ? <p className="m-0 max-w-3xl text-lg">{department.summary}</p> : null}
          <p className="m-0 text-base text-[#44534D]">
            {cities.length === 1 ? "1 ciudad o pueblo publicado" : `${cities.length} ciudades y pueblos publicados`}
            {cities.length > 0 ? `: ${namesSummary(cities, 4)}.` : "."}
          </p>
        </div>
        <ul className="m-0 grid list-none grid-cols-1 gap-4 p-0 sm:grid-cols-2 lg:grid-cols-3">
          {cities.map((c) => (
            <li key={c.slug}>
              <CityTile city={c} />
            </li>
          ))}
        </ul>
      </main>
    </>
  );
}
