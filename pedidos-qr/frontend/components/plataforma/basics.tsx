// Piezas pequeñas de las pantallas públicas: cabecera, foto, JSON-LD, marca
// de ejemplo y el aviso de "Muy pronto" del chat.

import Link from "next/link";
import type { ReactNode } from "react";

import { imageURL } from "@/lib/images";
import { platformName } from "@/lib/plataforma/config";
import { serializeJsonLd } from "@/lib/plataforma/seo";
import type { Photo } from "@/lib/plataforma/types";

import { TITLE_FONT } from "./fonts";

export function SiteHeader({ children }: { children?: ReactNode }) {
  return (
    <header className="mx-auto flex h-15 w-full max-w-6xl items-center justify-between gap-4 px-5">
      <Link href="/" className={`${TITLE_FONT} flex min-h-11 items-center text-[17px] font-bold text-[#17231F] no-underline`}>
        {platformName()}
      </Link>
      {children}
    </header>
  );
}

/**
 * Foto de un lugar o evento. Si la llave no es válida, o mientras carga, se
 * ve el color de fondo en su lugar.
 */
export function PlacePhoto({
  photo,
  className = "",
  eager = false,
  fallback = "#E3EEE8",
}: {
  photo: Photo | null | undefined;
  className?: string;
  eager?: boolean;
  fallback?: string;
}) {
  const src = imageURL(photo?.key ?? null);
  return (
    <div className={`overflow-hidden ${className}`} style={{ backgroundColor: fallback }}>
      {src ? (
        // eslint-disable-next-line @next/next/no-img-element -- ilustraciones SVG y fotos ya reducidas por la API
        <img
          src={src}
          alt={photo?.alt ?? ""}
          loading={eager ? "eager" : "lazy"}
          fetchPriority={eager ? "high" : undefined}
          decoding="async"
          className="block size-full object-cover"
        />
      ) : null}
    </div>
  );
}

/** Datos estructurados de schema.org, con `<` escapado (N1.5). */
export function JsonLd({ data }: { data: Record<string, unknown> | Record<string, unknown>[] }) {
  return <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: serializeJsonLd(data) }} />;
}

/** Marca de datos ficticios. `small` para las tarjetas de las listas. */
export function ExampleBadge({ className = "", small = false }: { className?: string; small?: boolean }) {
  const size = small ? "px-1.5 py-0 text-[15px] leading-tight" : "px-2.5 py-0.5 text-[15px]";
  return (
    <span
      className={`inline-flex shrink-0 items-center rounded-full bg-[#17231F] font-bold text-white ${size} ${className}`}
    >
      Ejemplo
    </span>
  );
}

/**
 * Botón fijo de escribir. El chat llega en N4: por ahora abre un aviso. Usa el
 * atributo `popover` del navegador, así que no necesita JavaScript.
 */
export function ComingSoonButton({
  id,
  label,
  message,
  bg,
  color,
}: {
  id: string;
  label: string;
  message: string;
  bg: string;
  color: string;
}) {
  return (
    <>
      <button
        type="button"
        popoverTarget={id}
        className="flex min-h-[58px] w-full cursor-pointer items-center justify-center rounded-[14px] px-5 text-lg font-bold shadow-[0_6px_18px_rgba(0,0,0,0.18)]"
        style={{ backgroundColor: bg, color }}
      >
        {label}
      </button>
      <div
        id={id}
        popover="auto"
        role="dialog"
        aria-label={label}
        className="m-auto w-[min(92vw,420px)] rounded-[18px] bg-white p-6 text-[#17231F] shadow-xl backdrop:bg-black/40"
      >
        <p className={`${TITLE_FONT} m-0 text-2xl font-bold`}>Muy pronto</p>
        <p className="mt-2 mb-5 text-[17px] leading-snug">{message}</p>
        <button
          type="button"
          popoverTarget={id}
          popoverTargetAction="hide"
          className="min-h-11 w-full cursor-pointer rounded-[14px] bg-[#17231F] px-4 text-[17px] font-bold text-white"
        >
          Entendido
        </button>
      </div>
    </>
  );
}

/** Enlace de texto subrayado con área táctil de 44 px. */
export function TextLink({ href, children, className = "" }: { href: string; children: ReactNode; className?: string }) {
  return (
    <Link href={href} className={`inline-flex min-h-11 items-center underline underline-offset-4 ${className}`}>
      {children}
    </Link>
  );
}
