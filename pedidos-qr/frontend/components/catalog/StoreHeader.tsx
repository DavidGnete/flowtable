import Image from "next/image";

import { cx } from "@/components/ui";
import { imageURL } from "@/lib/images";

type Props = {
  name: string;
  /** "Carta" o "Catálogo", según el tipo de negocio. */
  title: string;
  /** Punto del QR ("Mesa 7"); null si el QR es del local completo. */
  pointLabel?: string | null;
  logoKey?: string | null;
  coverKey?: string | null;
  /** Ancho que ocupa la portada, para pedir la imagen del tamaño justo. */
  coverSizes?: string;
  /** Precarga la portada (es lo primero que se ve en el catálogo). */
  preload?: boolean;
  /** Vista previa del panel: nombre más pequeño y sin h1 (no es el título de esa página). */
  compact?: boolean;
  className?: string;
};

/**
 * Encabezado del catálogo con la marca del local: portada (si hay) con un
 * degradado para que el texto se lea, y logo junto al nombre. Sin portada ni
 * logo es la franja con el color de marca.
 */
export function StoreHeader({
  name,
  title,
  pointLabel,
  logoKey,
  coverKey,
  coverSizes = "(max-width: 768px) 100vw, 768px",
  preload = false,
  compact = false,
  className,
}: Props) {
  const cover = imageURL(coverKey ?? null);
  const logo = imageURL(logoKey ?? null);
  const Name = compact ? "p" : "h1";
  // Nombres largos ("Pizzería Don Luigi de la Esquina del Parque") bajan de tamaño
  // para no ocupar media pantalla del celular.
  const size = name.length > 36 ? 2 : name.length > 22 ? 1 : 0;
  const nameSize = compact
    ? ["text-3xl", "text-2xl", "text-xl"][size]
    : ["text-4xl", "text-3xl sm:text-4xl", "text-2xl sm:text-3xl"][size];

  const text = (
    <div className="flex items-center gap-4">
      {logo && (
        <StoreLogo
          src={logo}
          className={compact ? "size-14" : "size-16 sm:size-20"}
          sizes={compact ? "56px" : "(max-width: 640px) 64px, 80px"}
        />
      )}
      <div className="min-w-0">
        <p className="text-sm font-semibold tracking-wide uppercase opacity-85">{title}</p>
        <Name
          className={cx("mt-1 font-ui-title leading-[1.05] font-bold text-balance break-words", nameSize)}
        >
          {name}
        </Name>
      </div>
    </div>
  );
  const point = pointLabel ? (
    <p
      className={cx(
        "mt-4 inline-flex min-h-9 items-center rounded-ui px-3 font-semibold",
        cover ? "bg-black/35 backdrop-blur-sm" : "bg-ui-on-accent/15",
      )}
    >
      {pointLabel}
    </p>
  ) : null;

  if (!cover) {
    return (
      <header
        className={cx(
          "bg-ui-accent px-5 pt-10 pb-7 text-ui-on-accent",
          !compact && "sm:rounded-b-ui-lg",
          className,
        )}
      >
        {text}
        {point}
      </header>
    );
  }

  // Mientras carga la portada se ve el color de marca bajo el degradado: el
  // texto blanco se lee siempre, con o sin imagen.
  return (
    <header
      className={cx(
        "relative isolate overflow-hidden bg-ui-accent text-white",
        !compact && "sm:rounded-b-ui-lg",
        className,
      )}
    >
      <Image src={cover} alt="" fill sizes={coverSizes} preload={preload} className="-z-10 object-cover" />
      <div
        aria-hidden
        className="absolute inset-0 -z-10 bg-linear-to-t from-black/80 via-black/50 to-black/20"
      />
      <div
        className={cx(
          "flex flex-col justify-end px-5 pt-16 pb-6 [text-shadow:0_1px_2px_rgb(0_0_0/0.35)]",
          compact ? "min-h-48" : "min-h-56 sm:min-h-64",
        )}
      >
        {text}
        {point && <div>{point}</div>}
      </div>
    </header>
  );
}

/** Logo del local: cuadrado, mostrado redondo y sin recortar. */
export function StoreLogo({ src, className, sizes }: { src: string; className?: string; sizes: string }) {
  return (
    <span
      className={cx(
        "relative block shrink-0 overflow-hidden rounded-full bg-white shadow-ui ring-2 ring-white/90",
        className,
      )}
    >
      <Image src={src} alt="" fill sizes={sizes} className="object-contain p-[6%]" />
    </span>
  );
}
