// import { QuantityStepper } from "@/components/ui/QuantityStepper".

import { cx } from "./variants";

type Props = {
  value: number;
  onChange: (value: number) => void;
  min?: number;
  max?: number;
  /** Nombre de lo que se cuenta, para el lector de pantalla: "Pizza margarita". */
  itemName?: string;
  /** Anuncia el número al cambiar (útil cuando nada más en pantalla lo dice). */
  announce?: boolean;
  className?: string;
};

const step =
  "grid size-11 place-items-center rounded-ui text-xl leading-none text-ui-text transition-colors " +
  "hover:bg-ui-subtle disabled:cursor-not-allowed disabled:opacity-35 " +
  "focus-visible:outline-3 focus-visible:outline-offset-1 focus-visible:outline-ui-text";

/** − cantidad +, con objetivos de 44 px. No baja de `min` ni sube de `max`. */
export function QuantityStepper({
  value,
  onChange,
  min = 1,
  max = 99,
  itemName,
  announce,
  className,
}: Props) {
  const of = itemName ? ` de ${itemName}` : "";
  return (
    <div
      className={cx(
        "inline-flex items-center gap-0.5 rounded-ui border border-ui-field bg-ui-surface p-0.5",
        className,
      )}
    >
      <button
        type="button"
        aria-label={`Quitar uno${of}`}
        disabled={value <= min}
        onClick={() => onChange(Math.max(min, value - 1))}
        className={step}
      >
        <span aria-hidden>−</span>
      </button>
      <span
        className="min-w-7 text-center text-lg font-semibold tabular-nums"
        aria-live={announce ? "polite" : undefined}
      >
        {value}
      </span>
      <button
        type="button"
        aria-label={`Agregar uno${of}`}
        disabled={value >= max}
        onClick={() => onChange(Math.min(max, value + 1))}
        className={step}
      >
        <span aria-hidden>+</span>
      </button>
    </div>
  );
}
