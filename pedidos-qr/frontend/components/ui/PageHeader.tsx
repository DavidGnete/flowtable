import Link from "next/link";
import type { ReactNode } from "react";

import { BackIcon } from "./icons";
import { cx } from "./variants";

type Props = {
  title: string;
  /** Línea pequeña arriba del título, p. ej. el nombre del local. */
  eyebrow?: ReactNode;
  /** Una frase que dice para qué sirve la pantalla. */
  description?: ReactNode;
  /** Enlace para volver: { href: "/panel/mi-local", label: "Inicio" }. */
  back?: { href: string; label: string };
  /** Acciones a la derecha (en celular, debajo): máximo una primaria. */
  actions?: ReactNode;
  className?: string;
};

/** Encabezado de cada pantalla del panel. */
export function PageHeader({ title, eyebrow, description, back, actions, className }: Props) {
  return (
    <header className={cx("flex flex-col gap-4 pb-6 sm:flex-row sm:items-end sm:justify-between", className)}>
      <div className="min-w-0">
        {back && (
          <Link
            href={back.href}
            className="-ml-2 mb-2 inline-flex min-h-11 items-center gap-1 rounded-ui px-2 text-sm font-semibold text-ui-muted hover:text-ui-text"
          >
            <BackIcon width={16} height={16} />
            {back.label}
          </Link>
        )}
        {eyebrow && <p className="text-sm font-semibold text-ui-muted">{eyebrow}</p>}
        <h1 className="font-ui-title text-3xl leading-tight font-bold tracking-tight text-balance">{title}</h1>
        {description && <p className="mt-1 max-w-prose text-ui-muted">{description}</p>}
      </div>
      {actions && <div className="flex shrink-0 flex-wrap gap-2">{actions}</div>}
    </header>
  );
}
