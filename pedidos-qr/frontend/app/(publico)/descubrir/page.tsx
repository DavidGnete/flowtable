import type { Metadata } from "next";
import Link from "next/link";
import { connection } from "next/server";
import type { ReactNode } from "react";

import { JsonLd, SiteHeader } from "@/components/plataforma/basics";
import { CityTile, EventRow, PlaceRow } from "@/components/plataforma/cards";
import { TITLE_FONT } from "@/components/plataforma/fonts";
import { getDiscover, requestTime } from "@/lib/plataforma/api.server";
import { breadcrumbJsonLd, pageMetadata, titles } from "@/lib/plataforma/seo";

// Las ciudades publicadas y, debajo, los eventos y los lugares de todas ellas.
export const instant = false;

const DESCRIPTION =
  "Ciudades y pueblos publicados, los próximos eventos y los restaurantes, hoteles y sitios turísticos para visitar.";

export async function generateMetadata(): Promise<Metadata> {
  await connection();
  return pageMetadata({ title: titles.discover(), description: DESCRIPTION, path: "/descubrir" });
}

export default async function DiscoverPage() {
  await connection();
  const res = await getDiscover(8);
  const data = res.kind === "ok" ? res.data : { cities: [], events: [], placeGroups: [] };
  const now = await requestTime();
  // "Ver todos" lleva a la ciudad solo si hay una sola; con varias, a cada ciudad.
  const onlyCity = data.cities.length === 1 ? data.cities[0] : null;

  return (
    <>
      <SiteHeader />
      <JsonLd data={breadcrumbJsonLd([{ name: "Inicio", path: "/" }, { name: "Descubrir", path: "/descubrir" }])} />
      <main className="mx-auto flex w-full max-w-6xl flex-col gap-12 px-5 pt-4 pb-16">
        <div className="flex flex-col gap-3">
          <h1 className={`${TITLE_FONT} m-0 text-[46px] leading-none font-extrabold tracking-[-0.5px]`}>Descubrir</h1>
          <p className="m-0 max-w-2xl text-lg text-[#44534D]">
            Elige una ciudad o un pueblo, o mira lo que viene: eventos, lugares para comer, dormir y visitar.
          </p>
        </div>

        <Section id="ciudades" title="Ciudades y pueblos">
          {data.cities.length > 0 ? (
            <ul className="m-0 grid list-none grid-cols-1 gap-4 p-0 sm:grid-cols-2 lg:grid-cols-3">
              {data.cities.map((c) => (
                <li key={c.slug}>
                  <CityTile city={c} />
                </li>
              ))}
            </ul>
          ) : (
            <Empty>Muy pronto publicamos las primeras ciudades.</Empty>
          )}
        </Section>

        <Section
          id="eventos"
          title="Próximos eventos"
          more={onlyCity && data.events.length > 0 ? { href: `/${onlyCity.slug}/eventos`, label: "Ver todos" } : null}
        >
          {data.events.length > 0 ? (
            <List>
              {data.events.map((e) => (
                <li key={`${e.city.slug}/${e.slug}`}>
                  <EventRow event={e} now={now} showCity={!onlyCity} />
                </li>
              ))}
            </List>
          ) : (
            <Empty>Todavía no hay eventos próximos.</Empty>
          )}
        </Section>

        {data.placeGroups.length > 0 ? (
          data.placeGroups.map((g, i) => (
            <Section
              key={g.type.slug}
              id={i === 0 ? "lugares" : `lugares-${g.type.pathSegment}`}
              title={g.type.namePlural}
              more={onlyCity ? { href: `/${onlyCity.slug}/${g.type.pathSegment}`, label: "Ver todos" } : null}
            >
              <List>
                {g.places.map((p) => (
                  <li key={`${p.city.slug}/${p.slug}`}>
                    <PlaceRow place={p} showCity={!onlyCity} />
                  </li>
                ))}
              </List>
            </Section>
          ))
        ) : (
          <Section id="lugares" title="Lugares">
            <Empty>Todavía no hay lugares publicados.</Empty>
          </Section>
        )}
      </main>
    </>
  );
}

function Section({
  id,
  title,
  more,
  children,
}: {
  id: string;
  title: string;
  more?: { href: string; label: string } | null;
  children: ReactNode;
}) {
  return (
    <section id={id} aria-labelledby={`${id}-titulo`} className="flex scroll-mt-4 flex-col gap-5">
      <div className="flex items-end justify-between gap-3">
        <h2 id={`${id}-titulo`} className={`${TITLE_FONT} m-0 text-[26px] font-bold`}>
          {title}
        </h2>
        {more ? (
          <Link href={more.href} className="inline-flex min-h-11 items-end text-base font-bold text-[#0B5D4B] underline underline-offset-4">
            {more.label}
          </Link>
        ) : null}
      </div>
      {children}
    </section>
  );
}

function List({ children }: { children: ReactNode }) {
  return <ul className="m-0 grid list-none grid-cols-1 gap-[18px] p-0 md:grid-cols-2 md:gap-x-10">{children}</ul>;
}

function Empty({ children }: { children: ReactNode }) {
  return <p className="m-0 rounded-[14px] bg-[#E3EEE8] p-4 text-base">{children}</p>;
}
