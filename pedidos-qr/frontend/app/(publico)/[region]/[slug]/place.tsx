// Página de un lugar (docs/diseno/2-perfil-gratis.png y 3-perfil-restaurante.png):
// su color cubre toda la página, foto cuadrada y hasta 2 más, horario, cómo
// llegar y el botón fijo de escribir. La carta no se muestra en N1.

import Link from "next/link";

import { ComingSoonButton, ExampleBadge, JsonLd, PlacePhoto } from "@/components/plataforma/basics";
import { TITLE_FONT } from "@/components/plataforma/fonts";
import { LocationMap } from "@/components/plataforma/maps";
import { pageTheme } from "@/lib/plataforma/colors";
import { breadcrumbJsonLd, placeJsonLd } from "@/lib/plataforma/seo";
import { formatSpecialDay, groupHours, openStatusText } from "@/lib/plataforma/time";
import type { PlaceDetail } from "@/lib/plataforma/types";

export function PlaceView({ place, now }: { place: PlaceDetail; now: Date }) {
  const theme = pageTheme(place.color);
  const [main, ...more] = place.photos;
  const open = openStatusText(place.openStatus, { now, timeZone: place.timezone });
  const hasHours = place.hours.some((h) => h.ranges.length > 0);
  const cityPath = `/${place.city.slug}`;

  return (
    <div className="flex flex-1 flex-col" style={{ backgroundColor: theme.bg, color: theme.text }}>
      <JsonLd data={placeJsonLd(place)} />
      <JsonLd
        data={breadcrumbJsonLd([
          { name: place.city.name, path: cityPath },
          { name: place.type.namePlural, path: `${cityPath}/${place.type.pathSegment}` },
          { name: place.name, path: `${cityPath}/${place.slug}` },
        ])}
      />
      <div className="mx-auto flex h-15 w-full max-w-6xl items-center px-5">
        <Link href={cityPath} className="inline-flex min-h-11 items-center text-base underline underline-offset-4">
          Volver a {place.city.name}
        </Link>
      </div>

      <main className="mx-auto grid w-full grid-cols-1 max-w-6xl flex-1 gap-[26px] px-5 pb-7 md:grid-cols-2 md:gap-12">
        <div className="flex flex-col gap-2.5 md:sticky md:top-6 md:self-start">
          <PlacePhoto photo={main} eager fallback={theme.bg} className="aspect-square w-full rounded-[18px]" />
          {more.length > 0 ? (
            <div className="grid grid-cols-2 gap-2.5">
              {more.slice(0, 2).map((p) => (
                <PlacePhoto key={p.key} photo={p} fallback={theme.bg} className="aspect-[1.4] w-full rounded-[14px]" />
              ))}
            </div>
          ) : null}
        </div>

        <div className="flex flex-col gap-[26px]">
          <div className="flex flex-col gap-2.5">
            <p className="m-0 flex flex-wrap items-center gap-2 text-base font-bold">
              <Link href={`${cityPath}/${place.type.pathSegment}`} className="underline-offset-4 hover:underline">
                {place.type.name}
              </Link>
              {place.isExample ? <ExampleBadge /> : null}
            </p>
            <h1 className={`${TITLE_FONT} m-0 text-[40px] leading-none font-extrabold tracking-[-0.5px] md:text-[46px]`}>
              {place.name}
            </h1>
            {place.description ? (
              <p className="m-0 text-lg leading-[1.45] whitespace-pre-line">{place.description}</p>
            ) : null}
            {open ? <p className="m-0 text-[17px] font-bold">{open}</p> : null}
          </div>

          {hasHours ? (
            <section aria-labelledby="horario" className="flex flex-col gap-2.5">
              <h2 id="horario" className="sr-only">
                Horario
              </h2>
              <dl className="m-0 grid grid-cols-[minmax(0,1fr)_auto] gap-x-4 gap-y-2 text-[17px]">
                {groupHours(place.hours).map((g) => (
                  <div key={g.label} className="contents">
                    <dt>{g.label}</dt>
                    <dd className="m-0 text-right font-bold">{g.value}</dd>
                  </div>
                ))}
              </dl>
            </section>
          ) : null}

          {place.specialDays.length > 0 ? (
            <section aria-labelledby="fechas-especiales" className="flex flex-col gap-2.5">
              <h2 id="fechas-especiales" className={`${TITLE_FONT} m-0 text-2xl font-bold`}>
                Fechas especiales
              </h2>
              <dl className="m-0 grid grid-cols-[minmax(0,1fr)_auto] gap-x-4 gap-y-2 text-[17px]">
                {place.specialDays.map((sd) => {
                  const f = formatSpecialDay(sd);
                  return (
                    <div key={sd.day} className="contents">
                      <dt>
                        {f.label}
                        {f.note ? <span className="block text-base opacity-90">{f.note}</span> : null}
                      </dt>
                      <dd className="m-0 text-right font-bold">{f.value}</dd>
                    </div>
                  );
                })}
              </dl>
            </section>
          ) : null}

          <LocationMap lat={place.lat} lng={place.lng} address={place.address} label={place.name} theme={theme} />

          <div className="sticky bottom-0 mt-auto -mx-5 px-5 pt-3 pb-4" style={{ backgroundColor: theme.bg }}>
            <ComingSoonButton
              id="escribir"
              label="Escribir al lugar"
              message="Muy pronto podrás escribirle a este lugar."
              bg={theme.buttonBg}
              color={theme.buttonText}
            />
          </div>
        </div>
      </main>
    </div>
  );
}
