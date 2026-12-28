// Página de un evento. Estructura inspirada en la página de evento de Luma
// (foto cuadrada a la izquierda; título, fecha, lugar y organizador a la
// derecha), con el diseño y los textos propios de la plataforma.

import Link from "next/link";

import { ComingSoonButton, ExampleBadge, JsonLd, PlacePhoto } from "@/components/plataforma/basics";
import { TITLE_FONT } from "@/components/plataforma/fonts";
import { LocationMap } from "@/components/plataforma/maps";
import { pageTheme } from "@/lib/plataforma/colors";
import { breadcrumbJsonLd, eventJsonLd } from "@/lib/plataforma/seo";
import { calendarTile, formatEventSchedule, timeZoneLabel } from "@/lib/plataforma/time";
import { isVirtualEvent, virtualJoinLink, type EventDetail } from "@/lib/plataforma/types";

/**
 * Evento virtual (N2.6): "Evento virtual" en lugar de la dirección, sin mapa,
 * y el botón "Ir al evento" con el dominio a la vista. El enlace lo escribe
 * quien organiza: se abre en otra pestaña, sin Referer ni acceso a esta
 * página, y sin pasarle reputación (nofollow ugc).
 */
function VirtualLocation({ event }: { event: EventDetail }) {
  const link = virtualJoinLink(event.joinUrl);
  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center gap-4">
        <div aria-hidden="true" className="flex size-[58px] flex-none items-center justify-center rounded-[14px] bg-white">
          <svg viewBox="0 0 24 24" width="30" height="30" fill="none" stroke="#17231F" strokeWidth="2" strokeLinejoin="round">
            <rect x="2.5" y="6" width="13" height="12" rx="2.5" />
            <path d="M15.5 10.5 21.5 7v10l-6-3.5Z" />
          </svg>
        </div>
        <div className="flex min-w-0 flex-col">
          <span className={`${TITLE_FONT} text-[22px] leading-tight font-bold`}>Evento virtual</span>
          {event.venueName ? <span className="text-[17px]">{event.venueName}</span> : null}
        </div>
      </div>
      {event.ended ? null : link ? (
        <div className="flex flex-col gap-1.5">
          <a
            href={link.href}
            target="_blank"
            rel="noopener noreferrer nofollow ugc"
            className="flex min-h-[58px] w-full items-center justify-center gap-2 rounded-[14px] bg-white px-5 text-lg font-bold text-[#17231F] no-underline shadow-[0_6px_18px_rgba(0,0,0,0.12)] hover:underline md:w-auto md:self-start"
          >
            Ir al evento
            <svg aria-hidden="true" viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="2.2">
              <path d="M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5" />
            </svg>
          </a>
          <span className="text-[15px]">
            Se abre en <strong>{link.host}</strong>
          </span>
        </div>
      ) : (
        <p className="m-0 text-[17px]">El enlace del evento todavía no está disponible.</p>
      )}
    </div>
  );
}

export function EventView({ event, now }: { event: EventDetail; now: Date }) {
  const theme = pageTheme(event.color);
  const [main, ...more] = event.photos;
  const schedule = formatEventSchedule(event.startsAt, event.endsAt, event.timezone, now);
  const tile = calendarTile(event.startsAt, event.timezone);
  const tz = timeZoneLabel(event.startsAt, event.timezone);
  const cityPath = `/${event.city.slug}`;
  const virtual = isVirtualEvent(event);

  return (
    <div className="flex flex-1 flex-col" style={{ backgroundColor: theme.bg, color: theme.text }}>
      <JsonLd data={eventJsonLd(event)} />
      <JsonLd
        data={breadcrumbJsonLd([
          { name: event.city.name, path: cityPath },
          { name: "Eventos", path: `${cityPath}/eventos` },
          { name: event.title, path: `${cityPath}/${event.slug}` },
        ])}
      />
      <div className="mx-auto flex h-15 w-full max-w-6xl items-center px-5">
        <Link href={cityPath} className="inline-flex min-h-11 items-center text-base underline underline-offset-4">
          Volver a {event.city.name}
        </Link>
      </div>

      <main className="mx-auto grid w-full grid-cols-1 max-w-6xl flex-1 gap-[26px] px-5 pb-7 md:grid-cols-[minmax(0,5fr)_minmax(0,6fr)] md:gap-12">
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
          {event.ended ? (
            <p role="status" className="m-0 rounded-[14px] bg-[#17231F] px-4 py-3 text-[17px] font-bold text-white">
              Este evento ya pasó
            </p>
          ) : null}

          <div className="flex flex-col gap-2.5">
            <p className="m-0 flex flex-wrap items-center gap-2 text-base font-bold">
              <Link href={`${cityPath}/eventos`} className="underline-offset-4 hover:underline">
                Evento en {event.city.name}
              </Link>
              {event.isExample ? <ExampleBadge /> : null}
            </p>
            <h1 className={`${TITLE_FONT} m-0 text-[40px] leading-none font-extrabold tracking-[-0.5px] md:text-[46px]`}>
              {event.title}
            </h1>
          </div>

          <div className="flex flex-col gap-4">
            {/* Fecha y hora, bien visibles */}
            <div className="flex items-center gap-4">
              <div
                aria-hidden="true"
                className="flex w-[58px] flex-none flex-col overflow-hidden rounded-[14px] bg-white text-center text-[#17231F]"
              >
                <span className="bg-[#17231F] py-0.5 text-[15px] font-bold tracking-wide text-white uppercase">
                  {tile.month}
                </span>
                <span className={`${TITLE_FONT} py-1 text-[26px] leading-none font-extrabold`}>{tile.day}</span>
              </div>
              <div className="flex flex-col">
                <time dateTime={event.startsAt} className={`${TITLE_FONT} text-[22px] leading-tight font-bold`}>
                  {schedule.date}
                </time>
                <span className="text-[17px]">{schedule.time}</span>
                <span className="text-[15px] opacity-90">En {tz}</span>
              </div>
            </div>

            {/* Lugar: virtual (enlace, sin mapa) o presencial */}
            {virtual ? (
              <VirtualLocation event={event} />
            ) : event.venueName || event.address ? (
              <div className="flex items-center gap-4">
                <div aria-hidden="true" className="flex size-[58px] flex-none items-center justify-center rounded-[14px] bg-white">
                  <svg viewBox="0 0 24 24" width="28" height="28" fill={theme.pin}>
                    <path d="M12 22s-7-7.2-7-12.2A7 7 0 0 1 19 9.8C19 14.8 12 22 12 22Z" />
                    <circle cx="12" cy="9.8" r="2.6" fill="#FFFFFF" />
                  </svg>
                </div>
                <div className="flex min-w-0 flex-col">
                  {event.place ? (
                    <Link
                      href={`${cityPath}/${event.place.slug}`}
                      className={`${TITLE_FONT} text-[22px] leading-tight font-bold underline underline-offset-4`}
                    >
                      {event.place.name}
                    </Link>
                  ) : event.venueName ? (
                    <span className={`${TITLE_FONT} text-[22px] leading-tight font-bold`}>{event.venueName}</span>
                  ) : null}
                  {event.address ? <span className="text-[17px]">{event.address}</span> : null}
                </div>
              </div>
            ) : null}

            {event.hostName ? (
              <p className="m-0 text-[17px]">
                Organiza <strong>{event.hostName}</strong>
              </p>
            ) : null}
          </div>

          {event.description ? (
            <section aria-labelledby="acerca" className="flex flex-col gap-2.5">
              <h2 id="acerca" className={`${TITLE_FONT} m-0 text-2xl font-bold`}>
                Acerca del evento
              </h2>
              <p className="m-0 text-lg leading-[1.45] whitespace-pre-line">{event.description}</p>
            </section>
          ) : null}

          {virtual ? null : (
            <LocationMap
              lat={event.lat}
              lng={event.lng}
              // La dirección ya está arriba, junto al lugar.
              address=""
              label={event.venueName || event.title}
              theme={theme}
            />
          )}

          {!event.ended ? (
            <div className="sticky bottom-0 mt-auto -mx-5 px-5 pt-3 pb-4" style={{ backgroundColor: theme.bg }}>
              <ComingSoonButton
                id="escribir"
                label="Escribir al organizador"
                message="Muy pronto podrás escribirle a quien organiza este evento."
                bg={theme.buttonBg}
                color={theme.buttonText}
              />
            </div>
          ) : null}
        </div>
      </main>
    </div>
  );
}
