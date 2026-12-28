import { describe, expect, it } from "vitest";

import { mockResponse } from "./mock";
import {
  absoluteURL,
  breadcrumbJsonLd,
  buildSitemap,
  cityJsonLd,
  eventJsonLd,
  pageMetadata,
  placeJsonLd,
  robotsFor,
  serializeJsonLd,
  shareImageURL,
  titles,
  truncateDescription,
} from "./seo";
import type { EventDetail, PageResponse, PlaceDetail } from "./types";

const prod = { APP_ENV: "production", PUBLIC_BASE_URL: "https://ejemplo.co/" } as unknown as NodeJS.ProcessEnv;
const dev = { APP_ENV: "development", PUBLIC_BASE_URL: "http://localhost:3000" } as unknown as NodeJS.ProcessEnv;
const now = new Date("2026-12-30T15:00:00Z");

function page(slug: string): PageResponse {
  const res = mockResponse(`/public/cities/medellin/pages/${slug}`, now);
  if (res.kind !== "ok") throw new Error(`sin página ${slug}`);
  return res.data as PageResponse;
}
const place = (slug: string) => (page(slug) as { place: PlaceDetail }).place;
const event = (slug: string) => (page(slug) as { event: EventDetail }).event;

describe("serializeJsonLd", () => {
  it("escapa < para que </script> no cierre la etiqueta", () => {
    const out = serializeJsonLd({ name: "Bar </script><script>alert(1)</script>" });
    expect(out).not.toContain("<");
    expect(out).toContain("\\u003c/script>");
    // Sigue siendo el mismo JSON.
    expect(JSON.parse(out)).toEqual({ name: "Bar </script><script>alert(1)</script>" });
  });

  it("escapa también dentro de JSON-LD de un lugar con texto malicioso", () => {
    const p = { ...place("fonda-la-palma"), description: "</script><img src=x onerror=alert(1)>" };
    expect(serializeJsonLd(placeJsonLd(p, prod))).not.toMatch(/<\/script/i);
  });
});

describe("JSON-LD", () => {
  it("lugar: usa el schemaType del tipo, con dirección, geo y horario", () => {
    const ld = placeJsonLd(place("fonda-la-palma"), prod);
    expect(ld).toMatchObject({
      "@context": "https://schema.org",
      "@type": "Restaurant",
      name: "Fonda La Palma",
      url: "https://ejemplo.co/medellin/fonda-la-palma",
      address: { "@type": "PostalAddress", addressLocality: "Medellín", addressCountry: "CO" },
      geo: { "@type": "GeoCoordinates", latitude: 6.2446, longitude: -75.5903 },
    });
    const hours = ld.openingHoursSpecification as { dayOfWeek: string; opens: string; closes: string }[];
    expect(hours).toContainEqual({
      "@type": "OpeningHoursSpecification",
      dayOfWeek: "https://schema.org/Tuesday",
      opens: "11:30",
      closes: "21:00",
    });
    // Las fotos de ejemplo son SVG: no sirven como imagen para Google.
    expect(ld.image).toBeUndefined();
  });

  it("lugar sin coordenadas ni horario no publica campos vacíos", () => {
    const p = { ...place("hotel-los-balcones"), lat: null, lng: null };
    const ld = placeJsonLd(p, prod);
    expect(ld["@type"]).toBe("Hotel");
    expect(ld).not.toHaveProperty("geo");
    expect(ld).not.toHaveProperty("openingHoursSpecification");
  });

  it("evento: fechas, lugar, organizador y estado", () => {
    const e = event("festival-de-cometas");
    const ld = eventJsonLd({ ...e, photos: [{ key: "stores/a/b.jpg", alt: "" }] }, prod);
    expect(ld).toMatchObject({
      "@type": "Event",
      name: "Festival de cometas",
      startDate: e.startsAt,
      endDate: e.endsAt,
      eventStatus: "https://schema.org/EventScheduled",
      image: ["https://ejemplo.co/api/public/images/stores/a/b.jpg"],
      organizer: { "@type": "Organization", name: "Colectivo Vientos del Morro" },
      location: {
        "@type": "Place",
        name: "Mirador Las Cometas",
        url: "https://ejemplo.co/medellin/mirador-las-cometas",
      },
    });
  });

  it("evento presencial: Offline y Place", () => {
    const ld = eventJsonLd({ ...event("festival-de-cometas"), locationKind: "in_person", joinUrl: null }, prod);
    expect(ld.eventAttendanceMode).toBe("https://schema.org/OfflineEventAttendanceMode");
    expect(ld.location).toMatchObject({ "@type": "Place" });
  });

  it("evento virtual: Online y VirtualLocation con el enlace", () => {
    const e = {
      ...event("festival-de-cometas"),
      locationKind: "virtual" as const,
      joinUrl: "https://meet.google.com/abc-defg-hij?x=</script>",
      address: "",
      lat: null,
      lng: null,
      place: null,
    };
    const ld = eventJsonLd(e, prod);
    expect(ld.eventAttendanceMode).toBe("https://schema.org/OnlineEventAttendanceMode");
    expect(ld.location).toEqual({ "@type": "VirtualLocation", url: "https://meet.google.com/abc-defg-hij?x=%3C/script%3E" });
    // Aunque el enlace o el texto traigan "</script>", el JSON no cierra la etiqueta.
    const out = serializeJsonLd({ ...ld, description: "</script><script>alert(1)</script>" });
    expect(out).not.toContain("<");
  });

  it("evento virtual con enlace inválido: sin url", () => {
    const e = { ...event("festival-de-cometas"), locationKind: "virtual" as const, joinUrl: "javascript:alert(1)" };
    expect(eventJsonLd(e, prod).location).toEqual({ "@type": "VirtualLocation" });
  });

  it("ciudad: ItemList con la URL de cada lugar", () => {
    const ld = cityJsonLd({ slug: "medellin", name: "Medellín" }, [{ name: "Fonda La Palma", slug: "fonda-la-palma" }], prod);
    expect(ld).toMatchObject({
      "@type": "ItemList",
      itemListElement: [
        { "@type": "ListItem", position: 1, name: "Fonda La Palma", url: "https://ejemplo.co/medellin/fonda-la-palma" },
      ],
    });
  });

  it("migas de pan", () => {
    expect(
      breadcrumbJsonLd(
        [
          { name: "Medellín", path: "/medellin" },
          { name: "Hoteles", path: "/medellin/hoteles" },
        ],
        prod,
      ),
    ).toEqual({
      "@context": "https://schema.org",
      "@type": "BreadcrumbList",
      itemListElement: [
        { "@type": "ListItem", position: 1, name: "Medellín", item: "https://ejemplo.co/medellin" },
        { "@type": "ListItem", position: 2, name: "Hoteles", item: "https://ejemplo.co/medellin/hoteles" },
      ],
    });
  });
});

describe("títulos y metadatos", () => {
  it("títulos con el nombre de la plataforma", () => {
    expect(titles.category("Restaurantes", "Medellín", "Plaza")).toBe("Restaurantes en Medellín · Plaza");
    expect(titles.page("Fonda La Palma", "Medellín", "Plaza")).toBe("Fonda La Palma en Medellín · Plaza");
    expect(titles.events("Medellín", "Plaza")).toBe("Eventos en Medellín · Plaza");
    expect(titles.city("Medellín", ["Restaurantes", "Hoteles"], true, "Plaza")).toBe(
      "Medellín: eventos, restaurantes y hoteles · Plaza",
    );
    expect(titles.city("Jardín", [], false, "Plaza")).toBe("Jardín · Plaza");
  });

  it("sin variable, el nombre es [Nombre]", () => {
    expect(titles.discover()).toContain("[Nombre]");
  });

  it("recorta la descripción a ~155 caracteres sin partir palabras", () => {
    const long = "palabra ".repeat(40);
    const out = truncateDescription(long);
    expect(out.length).toBeLessThanOrEqual(155);
    expect(out.endsWith("palabra…")).toBe(true);
    expect(truncateDescription("  corta \n y   limpia ")).toBe("corta y limpia");
  });

  it("canónica, Open Graph y Twitter con la primera foto", () => {
    const meta = pageMetadata(
      { title: "Fonda", description: "Comida", path: "/medellin/fonda", imageKey: "stores/a/b.jpg", imageAlt: "Plato" },
      prod,
    );
    expect(meta.alternates?.canonical).toBe("https://ejemplo.co/medellin/fonda");
    expect(meta.title).toEqual({ absolute: "Fonda" });
    expect(meta.openGraph).toMatchObject({
      url: "https://ejemplo.co/medellin/fonda",
      locale: "es_CO",
      images: [{ url: "https://ejemplo.co/api/public/images/stores/a/b.jpg", alt: "Plato" }],
    });
    expect(meta.twitter).toMatchObject({ card: "summary_large_image" });
    expect(meta.robots).toEqual({ index: true, follow: true });
  });

  it("si la foto es SVG no pone imagen para compartir", () => {
    expect(shareImageURL("demo/pl-medellin.svg", prod)).toBeNull();
    const meta = pageMetadata({ title: "M", description: "d", path: "/medellin", imageKey: "demo/pl-medellin.svg" }, prod);
    expect(meta.openGraph).not.toHaveProperty("images");
    expect(meta.twitter).toMatchObject({ card: "summary" });
  });

  it("una llave inválida no se convierte en URL", () => {
    expect(shareImageURL("../secreto.jpg", prod)).toBeNull();
  });

  it("fuera de producción las páginas llevan noindex", () => {
    expect(pageMetadata({ title: "t", description: "d", path: "/" }, dev).robots).toEqual({
      index: false,
      follow: false,
    });
    expect(pageMetadata({ title: "t", description: "d", path: "/" }, {} as NodeJS.ProcessEnv).robots).toEqual({
      index: false,
      follow: false,
    });
  });

  it("URL base sin barra final y con valor por defecto", () => {
    expect(absoluteURL("/medellin", prod)).toBe("https://ejemplo.co/medellin");
    expect(absoluteURL("/", {} as NodeJS.ProcessEnv)).toBe("http://localhost:3000/");
  });
});

describe("robots", () => {
  it("solo producción permite indexar, con el sitemap", () => {
    expect(robotsFor(prod)).toEqual({
      rules: { userAgent: "*", allow: "/", disallow: ["/panel", "/m/"] },
      sitemap: "https://ejemplo.co/sitemap.xml",
    });
  });

  it.each([dev, { APP_ENV: "staging" }, {}])("cualquier otro ambiente: Disallow: / (%o)", (env) => {
    expect(robotsFor(env as NodeJS.ProcessEnv)).toEqual({ rules: { userAgent: "*", disallow: "/" } });
  });
});

describe("buildSitemap", () => {
  it("agrega / y /descubrir, sin duplicados ni rutas raras", () => {
    const out = buildSitemap(
      [
        { path: "/medellin", updatedAt: "2026-12-01T15:00:00Z" },
        { path: "/medellin", updatedAt: "2026-12-01T15:00:00Z" },
        { path: "https://otro.com/x", updatedAt: "" },
        { path: "//otro.com", updatedAt: "" },
        { path: "/medellin/hoteles", updatedAt: "no es fecha" },
      ],
      prod,
    );
    expect(out.map((e) => e.url)).toEqual([
      "https://ejemplo.co/",
      "https://ejemplo.co/descubrir",
      "https://ejemplo.co/medellin",
      "https://ejemplo.co/medellin/hoteles",
    ]);
    expect(out[2].lastModified).toEqual(new Date("2026-12-01T15:00:00Z"));
    expect(out[3]).not.toHaveProperty("lastModified");
  });
});
