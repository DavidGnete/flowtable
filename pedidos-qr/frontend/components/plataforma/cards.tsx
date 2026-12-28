// Filas de la lista de una ciudad (docs/diseno/1-medellin.png): miniatura
// cuadrada de 88 px arriba a la izquierda y el texto, compacto, a la derecha.
// Toda la fila es un enlace.

import Link from "next/link";

import { pageTheme, UI } from "@/lib/plataforma/colors";
import { openStatusText, formatEventMoment } from "@/lib/plataforma/time";
import { isVirtualEvent, type CityCard, type EventCard, type PlaceCard } from "@/lib/plataforma/types";

import { ExampleBadge, PlacePhoto } from "./basics";
import { TITLE_FONT } from "./fonts";

const ROW = "group flex items-start gap-3.5 rounded-[14px] text-[#17231F] no-underline";
const THUMB = "size-[88px] flex-none rounded-[14px]";
const NAME = `${TITLE_FONT} line-clamp-2 text-[17px] leading-[1.2] font-bold group-hover:underline group-hover:underline-offset-4`;
const SUMMARY = "truncate text-[15px] leading-snug text-[#44534D]";
// Si no cabe, la marca "Ejemplo" baja de línea: el estado nunca se corta.
const META = "flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-1 text-[15px] leading-snug";

export function PlaceRow({ place, showCity = false }: { place: PlaceCard; showCity?: boolean }) {
  const open = openStatusText(place.openStatus);
  const isOpen = place.openStatus.state === "open";
  return (
    <Link href={`/${place.city.slug}/${place.slug}`} className={ROW}>
      <PlacePhoto photo={place.photo} fallback={pageTheme(place.color).bg} className={THUMB} />
      <span className="flex min-w-0 flex-1 flex-col gap-0.5 pt-0.5">
        <strong className={NAME}>{place.name}</strong>
        <span className={SUMMARY}>
          {showCity ? `${place.type.name} en ${place.city.name}` : place.summary || place.type.name}
        </span>
        {open || place.isExample ? (
          <span className={META}>
            {open ? (
              <span className="whitespace-nowrap font-bold" style={{ color: isOpen ? UI.green : UI.muted }}>
                {open}
              </span>
            ) : null}
            {place.isExample ? <ExampleBadge small /> : null}
          </span>
        ) : null}
      </span>
    </Link>
  );
}

/** Marca de evento virtual (N2.6), junto a la de ejemplo. */
function VirtualBadge() {
  return (
    <span className="inline-flex shrink-0 items-center rounded-full bg-[#1F4FA3] px-1.5 py-0 text-[15px] leading-tight font-bold text-white">
      Virtual
    </span>
  );
}

export function EventRow({ event, now, showCity = false }: { event: EventCard; now?: Date; showCity?: boolean }) {
  const virtual = isVirtualEvent(event);
  const where = [event.venueName, showCity ? event.city.name : ""].filter(Boolean).join(" · ");
  return (
    <Link href={`/${event.city.slug}/${event.slug}`} className={ROW}>
      <PlacePhoto photo={event.photo} fallback={pageTheme(event.color).bg} className={THUMB} />
      <span className="flex min-w-0 flex-1 flex-col gap-0.5 pt-0.5">
        <span className="text-[15px] leading-snug font-bold" style={{ color: UI.red }}>
          <time dateTime={event.startsAt}>{formatEventMoment(event.startsAt, event.timezone, now)}</time>
        </span>
        <strong className={NAME}>{event.title}</strong>
        {where || virtual || event.isExample ? (
          <span className={META}>
            {virtual ? <VirtualBadge /> : null}
            {where ? <span className="min-w-0 truncate text-[#44534D]">{where}</span> : null}
            {event.isExample ? <ExampleBadge small /> : null}
          </span>
        ) : null}
      </span>
    </Link>
  );
}

/** Tarjeta de ciudad con su ilustración (descubrir y departamento). */
export function CityTile({ city }: { city: CityCard }) {
  return (
    <Link
      href={`/${city.slug}`}
      className="group flex flex-col overflow-hidden rounded-[18px] bg-[#E3EEE8] text-[#17231F] no-underline"
    >
      <PlacePhoto
        photo={city.coverKey ? { key: city.coverKey, alt: "" } : null}
        fallback={UI.sky}
        className="aspect-390/250 w-full"
      />
      <span className="flex flex-col gap-1 p-4">
        <strong className={`${TITLE_FONT} text-[26px] leading-none font-extrabold group-hover:underline`}>
          {city.name}
        </strong>
        <span className="text-base text-[#44534D]">{city.department.name}</span>
        {city.summary ? <span className="mt-1 line-clamp-2 text-base">{city.summary}</span> : null}
      </span>
    </Link>
  );
}
