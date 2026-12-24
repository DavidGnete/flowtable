import type { ReactNode } from "react";

import { cx } from "./variants";

type Props = {
  /** "Aún no tienes productos". */
  title: string;
  /** Qué ganas al hacerlo: "Agrégalos y tus clientes los verán al escanear el QR". */
  description?: ReactNode;
  /** Llamada a la acción: un Button o un Link con buttonClasses(). */
  action?: ReactNode;
  /** Ilustración o ícono opcional, decorativo. */
  icon?: ReactNode;
  className?: string;
};

/** Pantalla o sección vacía que dice qué falta y lleva a hacerlo. */
export function EmptyState({ title, description, action, icon, className }: Props) {
  return (
    <div
      className={cx(
        "flex flex-col items-center rounded-ui-lg border border-dashed border-ui-border px-6 py-12 text-center",
        className,
      )}
    >
      {icon && (
        <div aria-hidden className="mb-4 grid size-12 place-items-center rounded-full bg-ui-subtle text-ui-muted">
          {icon}
        </div>
      )}
      <h2 className="font-ui-title text-xl font-bold text-balance">{title}</h2>
      {description && <p className="mt-2 max-w-sm text-ui-muted text-pretty">{description}</p>}
      {action && <div className="mt-6">{action}</div>}
    </div>
  );
}
