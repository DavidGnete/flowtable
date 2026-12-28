// Buscadores (contracts.md N1.5): títulos, metadatos, JSON-LD de schema.org y
// robots según el ambiente. Funciones puras: el ambiente llega como argumento.

import type { Metadata, MetadataRoute } from "next";

import { imageURL } from "@/lib/images";

import { isIndexable, platformName, publicBaseURL } from "./config";
import { isVirtualEvent, virtualJoinLink, type CityCard, type EventDetail, type PlaceCard, type PlaceDetail, type Weekday } from "./types";

type Env = NodeJS.ProcessEnv;

// --- URL ---

/** URL absoluta de una ruta del sitio. */
export function absoluteURL(path: string, env: Env = process.env): string {
  const p = path.startsWith("/") ? path : `/${path}`;
  return `${publicBaseURL(env)}${p}`;
}

/** URL absoluta de una imagen, o null si la llave no es válida. */
export function absoluteImageURL(key: string | null | undefined, env: Env = process.env): string | null {
  const url = imageURL(key ?? null);
  if (!url) return null;
  return /^https?:\/\//.test(url) ? url : `${publicBaseURL(env)}${url}`;
}

/** Imagen para compartir: los SVG no sirven en Open Graph, así que no se ponen. */
export function shareImageURL(key: string | null | undefined, env: Env = process.env): string | null {
  if (!key || key.toLowerCase().endsWith(".svg")) return null;
  return absoluteImageURL(key, env);
}

// --- Textos ---

/** Recorta a ~155 caracteres sin partir palabras, con espacios normalizados. */
export function truncateDescription(text: string, max = 155): string {
  const clean = text.replace(/\s+/g, " ").trim();
  if (clean.length <= max) return clean;
  const cut = clean.slice(0, max - 1);
  const lastSpace = cut.lastIndexOf(" ");
  const base = lastSpace > max * 0.6 ? cut.slice(0, lastSpace) : cut;
  return `${base.replace(/[\s,.;:–-]+$/, "")}…`;
}

/** "eventos, restaurantes y hoteles". */
export function listJoin(items: string[]): string {
  if (items.length <= 1) return items.join("");
  return `${items.slice(0, -1).join(", ")} y ${items.at(-1)}`;
}

const lower = (s: string) => s.charAt(0).toLowerCase() + s.slice(1);

export const titles = {
  home: (name = platformName()) => `${name}: eventos y lugares de las ciudades y pueblos de Colombia`,
  discover: (name = platformName()) => `Descubre eventos y lugares · ${name}`,
  city: (city: string, typesPlural: string[], hasEvents: boolean, name = platformName()) => {
    const what = [...(hasEvents ? ["eventos"] : []), ...typesPlural.map(lower)];
    return what.length > 0 ? `${city}: ${listJoin(what)} · ${name}` : `${city} · ${name}`;
  },
  department: (department: string, name = platformName()) =>
    `${department}: ciudades y pueblos · ${name}`,
  category: (typePlural: string, city: string, name = platformName()) => `${typePlural} en ${city} · ${name}`,
  events: (city: string, name = platformName()) => `Eventos en ${city} · ${name}`,
  page: (pageName: string, city: string, name = platformName()) => `${pageName} en ${city} · ${name}`,
};

// --- Metadata de Next ---

export type PageMetaInput = {
  title: string;
  description: string;
  path: string;
  imageKey?: string | null;
  imageAlt?: string;
  type?: "website" | "article";
};

/** Robots de cada página: fuera de producción, noindex. */
export function robotsMeta(env: Env = process.env): Metadata["robots"] {
  return isIndexable(env) ? { index: true, follow: true } : { index: false, follow: false };
}

export function pageMetadata(input: PageMetaInput, env: Env = process.env): Metadata {
  const url = absoluteURL(input.path, env);
  const description = truncateDescription(input.description);
  const image = shareImageURL(input.imageKey, env);
  const images = image ? [{ url: image, alt: input.imageAlt ?? input.title }] : undefined;
  return {
    title: { absolute: input.title },
    description,
    alternates: { canonical: url },
    robots: robotsMeta(env),
    openGraph: {
      title: input.title,
      description,
      url,
      siteName: platformName(),
      locale: "es_CO",
      type: input.type ?? "website",
      ...(images ? { images } : {}),
    },
    twitter: {
      card: images ? "summary_large_image" : "summary",
      title: input.title,
      description,
      ...(images ? { images: images.map((i) => i.url) } : {}),
    },
  };
}

/** robots.txt: permite todo solo en producción (N1.5). */
export function robotsFor(env: Env = process.env): MetadataRoute.Robots {
  if (!isIndexable(env)) return { rules: { userAgent: "*", disallow: "/" } };
  return {
    rules: { userAgent: "*", allow: "/", disallow: ["/panel", "/m/"] },
    sitemap: absoluteURL("/sitemap.xml", env),
  };
}

/** sitemap.xml: / y /descubrir, más lo que entrega la API (ya filtrado a lo visible). */
export function buildSitemap(
  entries: { path: string; updatedAt: string }[],
  env: Env = process.env,
): MetadataRoute.Sitemap {
  const seen = new Set<string>();
  const out: MetadataRoute.Sitemap = [];
  for (const e of [{ path: "/" }, { path: "/descubrir" }, ...entries]) {
    // Solo rutas internas del sitio; nada de URLs absolutas ni rutas raras.
    if (!/^\/[a-z0-9/-]*$/.test(e.path) || e.path.includes("//") || seen.has(e.path)) continue;
    seen.add(e.path);
    const updated = "updatedAt" in e && e.updatedAt ? new Date(e.updatedAt) : undefined;
    out.push({
      url: absoluteURL(e.path, env),
      ...(updated && !Number.isNaN(updated.getTime()) ? { lastModified: updated } : {}),
    });
    if (out.length >= 50_000) break;
  }
  return out;
}

// --- JSON-LD (schema.org) ---

type JsonLd = Record<string, unknown>;

/**
 * JSON para un <script type="application/ld+json">. Escapa `<` como \u003c para
 * que un texto con `</script>` no cierre la etiqueta.
 */
export function serializeJsonLd(data: JsonLd | JsonLd[]): string {
  return JSON.stringify(data).replace(/</g, "\\u003c");
}

const DAY_URIS: Record<Weekday, string> = {
  1: "https://schema.org/Monday",
  2: "https://schema.org/Tuesday",
  3: "https://schema.org/Wednesday",
  4: "https://schema.org/Thursday",
  5: "https://schema.org/Friday",
  6: "https://schema.org/Saturday",
  7: "https://schema.org/Sunday",
};

function images(photos: { key: string }[], env: Env): string[] {
  return photos.map((p) => shareImageURL(p.key, env)).filter((u): u is string => u !== null);
}

function geo(lat: number | null, lng: number | null): JsonLd | undefined {
  if (lat === null || lng === null) return undefined;
  return { "@type": "GeoCoordinates", latitude: lat, longitude: lng };
}

function postalAddress(street: string, locality: string): JsonLd {
  return {
    "@type": "PostalAddress",
    ...(street ? { streetAddress: street } : {}),
    addressLocality: locality,
    addressCountry: "CO",
  };
}

/** Quita las llaves sin valor para no publicar campos vacíos. */
function compact(obj: JsonLd): JsonLd {
  return Object.fromEntries(
    Object.entries(obj).filter(([, v]) => v !== undefined && v !== "" && !(Array.isArray(v) && v.length === 0)),
  );
}

export function placePath(cityRef: { slug: string }, slug: string): string {
  return `/${cityRef.slug}/${slug}`;
}

/** Lugar con el tipo de schema.org que dice su tipo de lugar (`schemaType`). */
export function placeJsonLd(place: PlaceDetail, env: Env = process.env): JsonLd {
  return compact({
    "@context": "https://schema.org",
    "@type": place.type.schemaType,
    name: place.name,
    description: place.description || place.summary,
    url: absoluteURL(placePath(place.city, place.slug), env),
    image: images(place.photos, env),
    address: postalAddress(place.address, place.city.name),
    geo: geo(place.lat, place.lng),
    openingHoursSpecification: place.hours.flatMap((h) =>
      h.ranges.map((r) => ({
        "@type": "OpeningHoursSpecification",
        dayOfWeek: DAY_URIS[h.weekday],
        opens: r.opens,
        closes: r.closes,
      })),
    ),
  });
}

export function eventJsonLd(event: EventDetail, env: Env = process.env): JsonLd {
  // Virtual (N2.4): VirtualLocation con el enlace, solo si es https válido.
  const virtual = isVirtualEvent(event);
  const where = virtual
    ? compact({ "@type": "VirtualLocation", url: virtualJoinLink(event.joinUrl)?.href })
    : compact({
        "@type": "Place",
        name: event.place?.name || event.venueName || event.city.name,
        ...(event.place ? { url: absoluteURL(placePath(event.city, event.place.slug), env) } : {}),
        address: postalAddress(event.address, event.city.name),
        geo: geo(event.lat, event.lng),
      });
  return compact({
    "@context": "https://schema.org",
    "@type": "Event",
    name: event.title,
    description: event.description,
    url: absoluteURL(placePath(event.city, event.slug), env),
    startDate: event.startsAt,
    endDate: event.endsAt,
    eventStatus: "https://schema.org/EventScheduled",
    eventAttendanceMode: virtual
      ? "https://schema.org/OnlineEventAttendanceMode"
      : "https://schema.org/OfflineEventAttendanceMode",
    image: images(event.photos, env),
    location: where,
    organizer: event.hostName ? { "@type": "Organization", name: event.hostName } : undefined,
  });
}

/** Ciudad: lista de sus lugares (y eventos) con su URL. */
export function cityJsonLd(
  city: Pick<CityCard, "slug" | "name">,
  items: { name: string; slug: string }[],
  env: Env = process.env,
): JsonLd {
  return {
    "@context": "https://schema.org",
    "@type": "ItemList",
    name: `Qué hacer en ${city.name}`,
    url: absoluteURL(`/${city.slug}`, env),
    itemListElement: items.map((item, i) => ({
      "@type": "ListItem",
      position: i + 1,
      name: item.name,
      url: absoluteURL(`/${city.slug}/${item.slug}`, env),
    })),
  };
}

export function breadcrumbJsonLd(items: { name: string; path: string }[], env: Env = process.env): JsonLd {
  return {
    "@context": "https://schema.org",
    "@type": "BreadcrumbList",
    itemListElement: items.map((item, i) => ({
      "@type": "ListItem",
      position: i + 1,
      name: item.name,
      item: absoluteURL(item.path, env),
    })),
  };
}

/** Descripción de una lista de lugares: "Fonda La Palma, Café El Beneficio y más". */
export function namesSummary(places: Pick<PlaceCard, "name">[], max = 3): string {
  const names = places.slice(0, max).map((p) => p.name);
  if (names.length === 0) return "";
  return places.length > max ? `${names.join(", ")} y más` : listJoin(names);
}
