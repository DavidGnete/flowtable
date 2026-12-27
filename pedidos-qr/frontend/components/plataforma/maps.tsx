// Mapa ilustrado propio (contracts.md N1.4): calles en cuadrícula y un río,
// al estilo de docs/diseno/. No usa proveedor de mapas ni dependencias.

import { pointColor, type PageTheme } from "@/lib/plataforma/colors";
import { googleMapsURL, projectPoints } from "@/lib/plataforma/map";

import { TITLE_FONT } from "./fonts";

export type MapItem = {
  key: string;
  name: string;
  href: string;
  color: string;
  lat: number | null;
  lng: number | null;
};

const W = 350;
const H = 190;

/** Mapa de la ciudad con un punto por lugar o evento. Cada punto es un enlace. */
export function CityMap({ items, cityName }: { items: MapItem[]; cityName: string }) {
  const points = projectPoints(items, { width: W, height: H, padding: 24 });
  if (points.length === 0) return null;
  return (
    <section aria-labelledby="mapa-titulo" className="flex flex-col gap-3">
      <h2 id="mapa-titulo" className={`${TITLE_FONT} m-0 text-[26px] font-bold`}>
        En el mapa
      </h2>
      <svg
        role="group"
        aria-label={`Mapa ilustrado de ${cityName} con ${points.length} ${points.length === 1 ? "punto" : "puntos"}`}
        viewBox={`0 0 ${W} ${H}`}
        className="block h-auto w-full rounded-[14px]"
      >
        <rect width={W} height={H} fill="#E3EEE8" />
        <path d="M170 -10 Q150 60 178 100 T166 200" fill="none" stroke="#8CC7D6" strokeWidth="16" />
        <path
          d="M0 50 H350 M0 100 H350 M0 150 H350 M50 0 V190 M110 0 V190 M230 0 V190 M296 0 V190"
          stroke="#FFFFFF"
          strokeWidth="8"
        />
        {points.map((p) => (
          <a key={p.key} href={p.href} aria-label={p.name}>
            <title>{p.name}</title>
            <circle cx={p.x} cy={p.y} r="12" fill={pointColor(p.color)} stroke="#FFFFFF" strokeWidth="3" />
          </a>
        ))}
      </svg>
      <p className="m-0 text-[15px] text-[#44534D]">Mapa ilustrado: las ubicaciones son aproximadas.</p>
    </section>
  );
}

/**
 * "Cómo llegar": mapa ilustrado con el marcador del lugar, la dirección escrita
 * y "Abrir en Google Maps". Sin coordenadas, solo la dirección.
 */
export function LocationMap({
  lat,
  lng,
  address,
  label,
  theme,
}: {
  lat: number | null;
  lng: number | null;
  address: string;
  label: string;
  theme: PageTheme;
}) {
  const hasCoords = lat !== null && lng !== null;
  if (!hasCoords && !address) return null;
  return (
    <section aria-labelledby="como-llegar" className="flex flex-col gap-2.5">
      <h2 id="como-llegar" className={`${TITLE_FONT} m-0 text-2xl font-bold`}>
        Cómo llegar
      </h2>
      {address ? <p className="m-0 text-[17px]">{address}</p> : null}
      {hasCoords ? (
        <>
          <svg
            role="img"
            aria-label={`Mapa ilustrado con la ubicación de ${label}`}
            viewBox="0 0 350 170"
            className="block h-auto w-full rounded-[14px]"
          >
            <rect width="350" height="170" fill={theme.mapBg} />
            <path d="M210 0 H350 V96 Q270 110 210 60Z" fill={theme.mapPark} />
            <path
              d="M-10 130 Q100 96 180 120 T360 60 M70 0 V170 M150 0 V170 M0 60 H200"
              stroke="#FFFFFF"
              strokeWidth="9"
              fill="none"
            />
            <path d="M246 86 c-18 -22 -22 -30 -22 -40 a22 22 0 0 1 44 0 c0 10 -4 18 -22 40Z" fill={theme.pin} />
            <circle cx="246" cy="46" r="8" fill="#FFFFFF" />
          </svg>
          <a
            href={googleMapsURL(lat, lng)}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex min-h-11 items-center self-start text-[17px] font-bold underline underline-offset-4"
          >
            Abrir en Google Maps
          </a>
        </>
      ) : null}
    </section>
  );
}
