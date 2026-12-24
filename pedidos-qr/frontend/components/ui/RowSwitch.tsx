"use client";

import { cx } from "./variants";

type Props = {
  /** Nombre accesible completo: "Pizza margarita disponible". */
  label: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
  /** Texto visible del estado: ["Disponible", "Agotado"]. */
  stateLabels: [on: string, off: string];
  disabled?: boolean;
  className?: string;
};

/**
 * Interruptor compacto para filas de una lista (producto disponible, QR activo).
 * A diferencia de Switch, no lleva etiqueta visible propia: dice su estado en
 * texto al lado y su nombre completo va en aria-label.
 */
export function RowSwitch({ label, checked, onChange, stateLabels, disabled, className }: Props) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={cx(
        "group inline-flex min-h-11 items-center gap-2.5 rounded-ui px-1 text-sm font-semibold",
        "focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ui-text",
        "disabled:cursor-not-allowed disabled:opacity-50",
        checked ? "text-ui-text" : "text-ui-muted",
        className,
      )}
    >
      <span
        aria-hidden
        className={cx(
          "relative inline-flex h-6 w-10 shrink-0 items-center rounded-full border-2 transition-colors duration-150",
          checked ? "border-ui-accent bg-ui-accent" : "border-ui-field bg-ui-subtle",
        )}
      >
        <span
          className={cx(
            "absolute left-0.5 size-4 rounded-full shadow-ui transition-transform duration-150",
            checked ? "translate-x-4 bg-ui-on-accent" : "bg-ui-muted",
          )}
        />
      </span>
      <span aria-hidden>{checked ? stateLabels[0] : stateLabels[1]}</span>
    </button>
  );
}
