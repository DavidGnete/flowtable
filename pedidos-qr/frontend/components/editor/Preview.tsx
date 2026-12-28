// Vista previa en vivo de la página pública, en tamaño celular. Usa las
// piezas y los textos de las páginas de N1 (foto, mapa, horario, fechas), así
// que cambia igual que la página real. No lleva enlaces ni datos estructurados.

import { PlacePhoto } from "@/components/plataforma/basics";
import { TITLE_FONT } from "@/components/plataforma/fonts";
import { LocationMap } from "@/components/plataforma/maps";
import { joinUrlDomain } from "@/lib/editor/virtual";
import { pageTheme } from "@/lib/plataforma/colors";
import { calendarTile, formatEventSchedule, groupHours, timeZoneLabel } from "@/lib/plataforma/time";
import type { EventDetail, PlaceDetail } from "@/lib/plataforma/types";

function Frame({
  color,
  cityName,
  path,
  children,
}: {
  color: string;
  cityName: string;
  path: string;
  children: React.ReactNode;
}) {
  const theme = pageTheme(color);
  return (
    <div className="flex flex-col gap-2">
      <p className="m-0 truncate text-center text-[15px]" title={path}>
        {path}
      </p>
      <div
        className="mx-auto w-full max-w-[390px] overflow-hidden rounded-[28px] border-[6px] border-[#17231F] shadow-[0_10px_30px_rgba(0,0,0,0.18)]"
        style={{ backgroundColor: theme.bg, color: theme.text }}
      >
        <div className="flex h-12 items-center px-5 text-base underline underline-offset-4">Volver a {cityName}</div>
        <div className="flex flex-col gap-[22px] px-5 pb-5">{children}</div>
      </div>
    </div>
  );
}

function Photos({ photos, bg }: { photos: PlaceDetail["photos"]; bg: string }) {
  const [main, ...more] = photos;
  return (
    <div className="flex flex-col gap-2.5">
      {main ? (
        <PlacePhoto photo={main} fallback={bg} className="aspect-square w-full rounded-[18px]" />
      ) : (
        <div className="flex aspect-square w-full items-center justify-center rounded-[18px] border-2 border-dashed border-current text-center text-[17px]">
          Aquí va tu foto principal
        </div>
      )}
      {more.length > 0 ? (
        <div className="grid grid-cols-2 gap-2.5">
          {more.slice(0, 2).map((p) => (
            <PlacePhoto key={p.key} photo={p} fallback={bg} className="aspect-[1.4] w-full rounded-[14px]" />
          ))}
        </div>
      ) : null}
    </div>
  );
}

function FakeButton({ label, bg, color }: { label: string; bg: string; color: string }) {
  return (
    <div
      aria-hidden="true"
      className="flex min-h-[58px] w-full items-center justify-center rounded-[14px] px-5 text-lg font-bold"
      style={{ backgroundColor: bg, color }}
    >
      {label}
    </div>
  );
}

export function PlacePreview({ place, path }: { place: PlaceDetail; path: string }) {
  const theme = pageTheme(place.color);
  const hasHours = place.hours.some((h) => h.ranges.length > 0);
  return (
    <Frame color={place.color} cityName={place.city.name} path={path}>
      <Photos photos={place.photos} bg={theme.bg} />
      <div className="flex flex-col gap-2.5">
        <p className="m-0 text-base font-bold">{place.type.name}</p>
        <p className={`${TITLE_FONT} m-0 text-[40px] leading-none font-extrabold tracking-[-0.5px] break-words`}>
          {place.name}
        </p>
        {place.description ? (
          <p className="m-0 text-lg leading-[1.45] whitespace-pre-line break-words">{place.description}</p>
        ) : (
          <p className="m-0 text-lg leading-[1.45] opacity-75">Aquí va lo que cuentes de tu lugar.</p>
        )}
      </div>
      {hasHours ? (
        <dl className="m-0 grid grid-cols-[minmax(0,1fr)_auto] gap-x-4 gap-y-2 text-[17px]">
          {groupHours(place.hours).map((g) => (
            <div key={g.label} className="contents">
              <dt>{g.label}</dt>
              <dd className="m-0 text-right font-bold">{g.value}</dd>
            </div>
          ))}
        </dl>
      ) : null}
      <LocationMap lat={place.lat} lng={place.lng} address={place.address} label={place.name} theme={theme} />
      <FakeButton label="Escribir al lugar" bg={theme.buttonBg} color={theme.buttonText} />
    </Frame>
  );
}

export function EventPreview({
  event,
  path,
  now,
  virtual,
  joinUrl,
}: {
  event: EventDetail;
  path: string;
  now: Date;
  virtual: boolean;
  joinUrl: string;
}) {
  const theme = pageTheme(event.color);
  const schedule = formatEventSchedule(event.startsAt, event.endsAt, event.timezone, now);
  const tile = calendarTile(event.startsAt, event.timezone);
  const tz = timeZoneLabel(event.startsAt, event.timezone);
  const domain = virtual ? joinUrlDomain(joinUrl) : null;
  return (
    <Frame color={event.color} cityName={event.city.name} path={path}>
      <Photos photos={event.photos} bg={theme.bg} />
      {event.ended ? (
        <p className="m-0 rounded-[14px] bg-[#17231F] px-4 py-3 text-[17px] font-bold text-white">Este evento ya pasó</p>
      ) : null}
      <div className="flex flex-col gap-2.5">
        <p className="m-0 text-base font-bold">Evento en {event.city.name}</p>
        <p className={`${TITLE_FONT} m-0 text-[40px] leading-none font-extrabold tracking-[-0.5px] break-words`}>
          {event.title}
        </p>
      </div>
      <div className="flex flex-col gap-4">
        <div className="flex items-center gap-4">
          <div className="flex w-[58px] flex-none flex-col overflow-hidden rounded-[14px] bg-white text-center text-[#17231F]">
            <span className="bg-[#17231F] py-0.5 text-[15px] font-bold tracking-wide text-white uppercase">
              {tile.month}
            </span>
            <span className={`${TITLE_FONT} py-1 text-[26px] leading-none font-extrabold`}>{tile.day}</span>
          </div>
          <div className="flex flex-col">
            <span className={`${TITLE_FONT} text-[22px] leading-tight font-bold`}>{schedule.date}</span>
            <span className="text-[17px]">{schedule.time}</span>
            <span className="text-[15px] opacity-90">En {tz}</span>
          </div>
        </div>
        {virtual ? (
          <div className="flex flex-col gap-1">
            <span className={`${TITLE_FONT} text-[22px] leading-tight font-bold`}>Evento virtual</span>
            {domain ? <span className="text-[17px]">Se abre en {domain}</span> : null}
          </div>
        ) : event.place || event.venueName || event.address ? (
          <div className="flex min-w-0 flex-col">
            {event.place || event.venueName ? (
              <span className={`${TITLE_FONT} text-[22px] leading-tight font-bold`}>
                {event.place?.name ?? event.venueName}
              </span>
            ) : null}
            {event.address ? <span className="text-[17px]">{event.address}</span> : null}
          </div>
        ) : null}
        {event.hostName ? (
          <p className="m-0 text-[17px]">
            Organiza <strong>{event.hostName}</strong>
          </p>
        ) : null}
      </div>
      {event.description ? (
        <div className="flex flex-col gap-2.5">
          <p className={`${TITLE_FONT} m-0 text-2xl font-bold`}>Acerca del evento</p>
          <p className="m-0 text-lg leading-[1.45] whitespace-pre-line break-words">{event.description}</p>
        </div>
      ) : null}
      {virtual && domain ? <FakeButton label="Ir al evento" bg="#FFFFFF" color="#17231F" /> : null}
      {!event.ended ? (
        <FakeButton label="Escribir al organizador" bg={theme.buttonBg} color={theme.buttonText} />
      ) : null}
    </Frame>
  );
}
