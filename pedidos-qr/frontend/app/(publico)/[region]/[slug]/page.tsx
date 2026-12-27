import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { getCityPage, requestTime, SLUG } from "@/lib/plataforma/api.server";
import { namesSummary, pageMetadata, titles } from "@/lib/plataforma/seo";
import { formatEventMoment } from "@/lib/plataforma/time";
import type { CityRegion, PageResponse } from "@/lib/plataforma/types";

import { loadCity, pageNumber } from "../data";

import { CategoryView, loadCategory } from "./category";
import { EventView } from "./event";
import { PlaceView } from "./place";

// /{ciudad}/{segmento}: si el segmento es el `pathSegment` de un tipo de lugar
// (sale de los datos, nunca del código) es una categoría; si no, la página de
// un lugar o un evento.
export const instant = false;

type Resolved =
  | { kind: "category"; region: CityRegion; type: CityRegion["placeTypes"][number] }
  | { kind: "page"; region: CityRegion; page: PageResponse };

async function resolve(citySlug: string, slug: string): Promise<Resolved> {
  const region = await loadCity(citySlug);
  const type = region.placeTypes.find((t) => t.pathSegment === slug);
  if (type) return { kind: "category", region, type };
  if (!SLUG.test(slug)) notFound();
  const res = await getCityPage(region.city.slug, slug);
  if (res.kind === "not_found") notFound();
  return { kind: "page", region, page: res.data };
}

export async function generateMetadata({ params, searchParams }: PageProps<"/[region]/[slug]">): Promise<Metadata> {
  const { region: citySlug, slug } = await params;
  const r = await resolve(citySlug, slug);
  const { city } = r.region;

  if (r.kind === "category") {
    const page = pageNumber((await searchParams).pagina);
    const { places } = await loadCategory(city.slug, r.type.pathSegment, page);
    const path = `/${city.slug}/${r.type.pathSegment}`;
    const meta = pageMetadata({
      title: titles.category(r.type.namePlural, city.name),
      description: `${r.type.count === 1 ? `1 ${r.type.name.toLowerCase()}` : `${r.type.count} ${r.type.namePlural.toLowerCase()}`} en ${city.name}: ${namesSummary(places)}. Horarios, ubicación y fotos.`,
      path,
      imageKey: places[0]?.photo.key ?? city.coverKey,
    });
    // Las páginas 2, 3… son su propia URL canónica.
    if (page > 1) meta.alternates = { canonical: `${String(meta.alternates?.canonical)}?pagina=${page}` };
    return meta;
  }

  if (r.page.kind === "place") {
    const place = r.page.place;
    return pageMetadata({
      title: titles.page(place.name, city.name),
      description: place.description || place.summary || `${place.type.name} en ${city.name}.`,
      path: `/${city.slug}/${place.slug}`,
      imageKey: place.photos[0]?.key,
      imageAlt: place.photos[0]?.alt,
    });
  }

  const event = r.page.event;
  const when = formatEventMoment(event.startsAt, event.timezone);
  return pageMetadata({
    title: titles.page(event.title, city.name),
    description: `${when}${event.venueName ? ` en ${event.venueName}` : ""}. ${event.description}`,
    path: `/${city.slug}/${event.slug}`,
    imageKey: event.photos[0]?.key,
    imageAlt: event.photos[0]?.alt,
    type: "article",
  });
}

export default async function CitySegmentPage({ params, searchParams }: PageProps<"/[region]/[slug]">) {
  const { region: citySlug, slug } = await params;
  const r = await resolve(citySlug, slug);

  if (r.kind === "category") {
    const page = pageNumber((await searchParams).pagina);
    return <CategoryView region={r.region} type={r.type} page={page} />;
  }
  const now = await requestTime();
  return r.page.kind === "place" ? (
    <PlaceView place={r.page.place} now={now} />
  ) : (
    <EventView event={r.page.event} now={now} />
  );
}
