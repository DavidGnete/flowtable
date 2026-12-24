// Piezas básicas del panel: botones de 44 px o más, campos de 16 px (sin
// zoom en iOS), avisos con texto. Tokens --p-*, iguales para todos los locales.

import type { ButtonHTMLAttributes, ReactNode } from "react";

type Variant = "primary" | "secondary" | "danger" | "ghost";

const variants: Record<Variant, string> = {
  primary: "bg-p-action text-p-on-action border-p-action",
  secondary: "bg-p-surface text-p-text border-p-border",
  danger: "bg-p-surface text-p-alert border-p-alert",
  ghost: "bg-transparent text-p-text border-transparent underline",
};

export function Button({
  variant = "secondary",
  className = "",
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant }) {
  return (
    <button
      type="button"
      {...props}
      className={`inline-flex min-h-11 items-center justify-center gap-2 rounded-lg border-2 px-4 font-semibold disabled:cursor-not-allowed disabled:opacity-50 ${variants[variant]} ${className}`}
    />
  );
}

export const inputClass =
  "min-h-11 w-full rounded-lg border-2 border-p-border bg-p-surface px-3 text-base text-p-text";

export function Field({
  label,
  hint,
  children,
}: {
  label: string;
  hint?: string;
  children: ReactNode;
}) {
  return (
    <label className="flex flex-col gap-1">
      <span className="font-semibold">{label}</span>
      {children}
      {hint && <span className="text-sm text-p-muted">{hint}</span>}
    </label>
  );
}

/** Interruptor grande con texto (nunca solo color). */
export function Toggle({
  checked,
  onChange,
  label,
  onText = "Sí",
  offText = "No",
  disabled,
  big,
}: {
  checked: boolean;
  onChange: (next: boolean) => void;
  label: string;
  onText?: string;
  offText?: string;
  disabled?: boolean;
  big?: boolean;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={`inline-flex items-center gap-3 rounded-full border-2 font-semibold disabled:opacity-50 ${
        big ? "min-h-16 px-6 text-xl" : "min-h-11 px-3"
      } ${checked ? "border-p-ready bg-p-ready text-p-on-action" : "border-p-border bg-p-surface text-p-text"}`}
    >
      <span
        aria-hidden="true"
        className={`inline-block rounded-full border-2 ${big ? "size-7" : "size-5"} ${
          checked ? "border-p-on-action bg-p-on-action" : "border-p-muted bg-transparent"
        }`}
      />
      {checked ? onText : offText}
    </button>
  );
}

export function Notice({
  tone = "info",
  children,
}: {
  tone?: "info" | "error" | "ok";
  children: ReactNode;
}) {
  const cls =
    tone === "error"
      ? "border-p-alert text-p-alert"
      : tone === "ok"
        ? "border-p-ready text-p-ready"
        : "border-p-border text-p-text";
  return (
    <div role={tone === "error" ? "alert" : "status"} className={`rounded-lg border-2 bg-p-surface p-3 ${cls}`}>
      {children}
    </div>
  );
}

export function Loading({ text = "Cargando…" }: { text?: string }) {
  return (
    <p aria-busy="true" className="py-8 text-center text-p-muted">
      {text}
    </p>
  );
}

export function LoadError({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <div className="flex flex-col items-start gap-3 py-6">
      <Notice tone="error">{message}</Notice>
      <Button onClick={onRetry}>Intentar de nuevo</Button>
    </div>
  );
}

export function PageTitle({ children, hint }: { children: ReactNode; hint?: ReactNode }) {
  return (
    <div className="mb-6">
      <h1 className="text-2xl font-bold">{children}</h1>
      {hint && <p className="mt-1 text-p-muted">{hint}</p>}
    </div>
  );
}

export function Card({ children, className = "" }: { children: ReactNode; className?: string }) {
  return <section className={`rounded-xl border-2 border-p-border bg-p-surface p-4 ${className}`}>{children}</section>;
}
