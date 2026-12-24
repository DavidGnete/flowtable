"use client";

import { useId, type ReactNode } from "react";

import { cx } from "./variants";

type Props = {
  label: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
  /** Frase que explica el efecto: "Tus clientes pueden pedir". */
  description?: ReactNode;
  /** Texto del estado actual, visible al lado: ["Abierto", "Cerrado"]. */
  stateLabels?: [on: string, off: string];
  /** lg: interruptor de abrir y cerrar el local. */
  size?: "md" | "lg";
  disabled?: boolean;
  className?: string;
};

/** Interruptor (role="switch"). Toda la fila es tocable; el estado se dice en texto, no solo en color. */
export function Switch({
  label,
  checked,
  onChange,
  description,
  stateLabels,
  size = "md",
  disabled,
  className,
}: Props) {
  const id = useId();
  const lg = size === "lg";
  return (
    // Cuadrícula: el interruptor queda junto a la etiqueta y la descripción usa todo el ancho
    // en celular (si no, el texto queda apretado en una columna angosta).
    <div className={cx("grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-1", className)}>
      <label
        htmlFor={id}
        className={cx("col-start-1 row-start-1 font-semibold text-ui-text", lg && "text-lg")}
      >
        {label}
      </label>
      {description && (
        <p id={`${id}-desc`} className="col-span-2 row-start-2 text-sm text-ui-muted sm:col-span-1">
          {description}
        </p>
      )}
      <div className="col-start-2 row-start-1 flex shrink-0 items-center gap-3 sm:row-span-2">
        {stateLabels && (
          <span
            aria-hidden
            className={cx("font-semibold tabular-nums", checked ? "text-ui-text" : "text-ui-muted")}
          >
            {checked ? stateLabels[0] : stateLabels[1]}
          </span>
        )}
        <button
          id={id}
          type="button"
          role="switch"
          aria-checked={checked}
          aria-describedby={description ? `${id}-desc` : undefined}
          disabled={disabled}
          onClick={() => onChange(!checked)}
          className={cx(
            "group relative inline-flex shrink-0 items-center rounded-full border-2 transition-colors duration-150",
            "focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ui-text",
            "disabled:cursor-not-allowed disabled:opacity-50",
            // Área táctil ≥44 px aunque el dibujo sea más pequeño.
            "before:absolute before:-inset-2 before:content-['']",
            lg ? "h-10 w-18" : "h-7 w-12",
            checked ? "border-ui-accent bg-ui-accent" : "border-ui-field bg-ui-subtle",
          )}
        >
          <span
            aria-hidden
            className={cx(
              "absolute rounded-full shadow-ui transition-transform duration-150",
              lg ? "left-1 size-7" : "left-0.5 size-5",
              checked ? cx("bg-ui-on-accent", lg ? "translate-x-8" : "translate-x-5") : "bg-ui-muted",
            )}
          />
        </button>
      </div>
    </div>
  );
}
