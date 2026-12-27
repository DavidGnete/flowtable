import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { JsonLd } from "@/components/plataforma/basics";
import { EventRow } from "@/components/plataforma/cards";
import { CityHeader, Pager } from "@/components/plataforma/city";
import { TITLE_FONT } from "@/components/plataforma/fonts";
import { getCityEvents, requestTime } from "@/lib/plataforma/api.server";
import { breadcrumbJsonLd, pageMetadata, titles } from "@/lib/plataforma/seo";

import { loadCity, PAGE_SIZE, pageNumber } from "../data";

// /{ciudad}/eventos: próximos eventos de la ciudad.
export const instant = false;

export async function generateMetadata({ params }: PageProps<"/[region]/eventos">): Promise<Metadata> {
  const { region: slug } = await params;
  const { city, eventCount } = await loadCity(slug);
  return pageMetadata({
    title: titles.events(city.name),
    description:
      eventCount > 0
        ? `${eventCount === 1 ? "1 evento próximo" : `${eventCount} eventos próximos`} en ${city.name}: fechas, horas, lugar y quién organiza.`
        : `Próximos eventos en ${city.name}: fechas, horas, lugar y quién organiza.`,
    path: `/${city.slug}/eventos`,
    imageKey: city.coverKey,
  });
}

export default async function CityEventsPage({ params, searchParams }: PageProps<"/[region]/eventos">) {
  const { region: slug } = await params;
  const region = await loadCity(slug);
  const { city } = region;
  const page = pageNumber((await searchParams).pagina);

  const res = await getCityEvents(city.slug, { limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE });
  if (res.kind === "not_found") notFound();
  const { events, total } = res.data;
  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  if (page > pages) notFound();
  const now = await requestTime();
  const path = `/${city.slug}/eventos`;

  return (
    <>
      <CityHeader region={region} active="events" isTitle={false} showSummary={false} />
      <JsonLd
        data={breadcrumbJsonLd([
          { name: city.name, path: `/${city.slug}` },
          { name: "Eventos", path },
        ])}
      />
      <main className="mx-auto flex w-full max-w-6xl flex-col gap-6 px-5 pt-7 pb-16">
        <h1 className={`${TITLE_FONT} m-0 text-[26px] font-bold`}>Eventos en {city.name}</h1>
        {events.length > 0 ? (
          <ul className="m-0 grid list-none grid-cols-1 gap-[18px] p-0 md:grid-cols-2 md:gap-x-10">
            {events.map((e) => (
              <li key={e.slug}>
                <EventRow event={e} now={now} />
              </li>
            ))}
          </ul>
        ) : (
          <p className="m-0 rounded-[14px] bg-[#E3EEE8] p-4 text-base">
            Todavía no hay eventos próximos en {city.name}.
          </p>
        )}
        <Pager basePath={path} page={page} pages={pages} />
      </main>
    </>
  );
}
