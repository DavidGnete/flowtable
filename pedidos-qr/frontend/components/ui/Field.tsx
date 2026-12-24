"use client";

import {
  useId,
  type InputHTMLAttributes,
  type ReactNode,
  type SelectHTMLAttributes,
  type TextareaHTMLAttributes,
} from "react";

import { cx } from "./variants";

type Common = {
  label: string;
  /** Ayuda corta debajo de la etiqueta: "En pesos, sin puntos". */
  hint?: ReactNode;
  /** Qué pasó y qué hacer: "Escribe un precio mayor a $0". Marca el campo como inválido. */
  error?: string;
  /** Muestra "(opcional)" junto a la etiqueta. Los obligatorios no llevan asterisco. */
  optional?: boolean;
  className?: string;
};

// 16 px evita el zoom automático de iOS al enfocar.
const control =
  "w-full min-h-11 rounded-ui border bg-ui-surface px-3 text-base text-ui-text placeholder:text-ui-muted " +
  "focus-visible:outline-3 focus-visible:outline-offset-1 focus-visible:outline-ui-text " +
  "disabled:cursor-not-allowed disabled:bg-ui-subtle disabled:opacity-70";

function controlClasses(invalid: boolean) {
  return cx(control, invalid ? "border-ui-danger border-2" : "border-ui-field");
}

function Shell({
  id,
  label,
  hint,
  error,
  optional,
  className,
  children,
}: Common & { id: string; children: ReactNode }) {
  return (
    <div className={cx("flex flex-col gap-1.5", className)}>
      <label htmlFor={id} className="font-semibold text-ui-text">
        {label}
        {optional && <span className="font-normal text-ui-muted"> (opcional)</span>}
      </label>
      {hint && (
        <p id={`${id}-hint`} className="-mt-1 text-sm text-ui-muted">
          {hint}
        </p>
      )}
      {children}
      {error && (
        <p id={`${id}-error`} className="flex items-start gap-1.5 text-sm font-semibold text-ui-danger">
          <span aria-hidden>!</span>
          {error}
        </p>
      )}
    </div>
  );
}

function a11y(id: string, hint: unknown, error: string | undefined) {
  const describedBy = cx(hint ? `${id}-hint` : null, error ? `${id}-error` : null) || undefined;
  return { id, "aria-describedby": describedBy, "aria-invalid": error ? true : undefined } as const;
}

type InputProps = Common &
  Omit<InputHTMLAttributes<HTMLInputElement>, "className" | "prefix"> & {
    /** Texto fijo antes del valor: "$". */
    prefix?: string;
    /** Texto fijo después del valor: "%". */
    suffix?: string;
  };

export function Input({ label, hint, error, optional, className, prefix, suffix, id, ...rest }: InputProps) {
  const auto = useId();
  const fid = id ?? auto;
  const input = (
    <input
      {...a11y(fid, hint, error)}
      className={cx(controlClasses(Boolean(error)), prefix && "pl-8", suffix && "pr-10")}
      {...rest}
    />
  );
  return (
    <Shell id={fid} label={label} hint={hint} error={error} optional={optional} className={className}>
      {prefix || suffix ? (
        <div className="relative">
          {prefix && (
            <span
              aria-hidden
              className="pointer-events-none absolute inset-y-0 left-3 grid place-items-center text-ui-muted"
            >
              {prefix}
            </span>
          )}
          {input}
          {suffix && (
            <span
              aria-hidden
              className="pointer-events-none absolute inset-y-0 right-3 grid place-items-center text-ui-muted"
            >
              {suffix}
            </span>
          )}
        </div>
      ) : (
        input
      )}
    </Shell>
  );
}

type TextareaProps = Common & Omit<TextareaHTMLAttributes<HTMLTextAreaElement>, "className">;

export function Textarea({ label, hint, error, optional, className, id, rows = 3, ...rest }: TextareaProps) {
  const auto = useId();
  const fid = id ?? auto;
  return (
    <Shell id={fid} label={label} hint={hint} error={error} optional={optional} className={className}>
      <textarea
        {...a11y(fid, hint, error)}
        rows={rows}
        className={cx(controlClasses(Boolean(error)), "py-2.5")}
        {...rest}
      />
    </Shell>
  );
}

type SelectProps = Common & Omit<SelectHTMLAttributes<HTMLSelectElement>, "className">;

export function Select({ label, hint, error, optional, className, id, children, ...rest }: SelectProps) {
  const auto = useId();
  const fid = id ?? auto;
  return (
    <Shell id={fid} label={label} hint={hint} error={error} optional={optional} className={className}>
      <select {...a11y(fid, hint, error)} className={controlClasses(Boolean(error))} {...rest}>
        {children}
      </select>
    </Shell>
  );
}

export type Choice<T extends string> = { value: T; label: string; hint?: string };

type ChoiceGroupProps<T extends string> = {
  legend: string;
  name: string;
  options: Choice<T>[];
  value: T;
  onChange: (value: T) => void;
  hint?: ReactNode;
  /** Opciones del mismo ancho en cuadrícula (2 por fila en celular). Útil con hint o con muchas opciones. */
  grid?: boolean;
  className?: string;
};

/**
 * Elegir una opción entre pocas, visibles a la vez (propina, preset, layout).
 * Radios nativos: el teclado y el lector de pantalla funcionan solos.
 */
export function ChoiceGroup<T extends string>({
  legend,
  name,
  options,
  value,
  onChange,
  hint,
  grid = false,
  className,
}: ChoiceGroupProps<T>) {
  return (
    <fieldset className={cx("flex flex-col gap-2", className)}>
      <legend className="mb-1.5 font-semibold text-ui-text">{legend}</legend>
      {hint && <p className="-mt-1 mb-1 text-sm text-ui-muted">{hint}</p>}
      <div
        className={
          grid
            ? "grid grid-cols-2 gap-2 sm:grid-cols-[repeat(auto-fill,minmax(10rem,1fr))]"
            : "flex flex-wrap gap-2"
        }
      >
        {options.map((o) => (
          <label
            key={o.value}
            className={cx(
              "flex min-h-11 cursor-pointer flex-col justify-center rounded-ui border px-4 py-2 transition-colors",
              "has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-ui-text",
              o.value === value
                ? "border-ui-accent bg-ui-accent text-ui-on-accent"
                : "border-ui-field bg-ui-surface text-ui-text hover:bg-ui-subtle",
            )}
          >
            <input
              type="radio"
              name={name}
              value={o.value}
              checked={o.value === value}
              onChange={() => onChange(o.value)}
              className="sr-only"
            />
            <span className="font-semibold">{o.label}</span>
            {o.hint && <span className="text-sm opacity-80">{o.hint}</span>}
          </label>
        ))}
      </div>
    </fieldset>
  );
}
