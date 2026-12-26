"use client";

import { useEffect, useState } from "react";

import { cx } from "@/components/ui";
import { copyText } from "@/lib/orders/clipboard";

type Props = {
  /** Lo que se copia (p. ej. "45000"). */
  value: string;
  /** Para el lector de pantalla: "Copiar el valor". */
  label: string;
  className?: string;
};

/**
 * Botón "Copiar" que cambia a "Copiado" por 2 s. Si el navegador no deja
 * copiar, dice "No se copió": el texto al lado se selecciona con un toque.
 */
export function CopyButton({ value, label, className }: Props) {
  const [state, setState] = useState<"idle" | "copied" | "failed">("idle");

  useEffect(() => {
    if (state === "idle") return;
    const id = window.setTimeout(() => setState("idle"), state === "copied" ? 2000 : 3500);
    return () => window.clearTimeout(id);
  }, [state]);

  return (
    <button
      type="button"
      aria-label={state === "idle" ? label : undefined}
      onClick={async () => setState((await copyText(value)) ? "copied" : "failed")}
      className={cx(
        "inline-flex min-h-11 shrink-0 items-center justify-center gap-1.5 rounded-ui border px-3.5 text-sm font-semibold whitespace-nowrap transition-colors",
        "focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ui-text",
        state === "copied"
          ? "border-ui-accent bg-ui-accent text-ui-on-accent"
          : "border-ui-field bg-ui-surface text-ui-text hover:bg-ui-subtle",
        className,
      )}
    >
      {state === "copied" ? <CheckMark /> : <CopyIcon />}
      <span aria-live="polite">
        {state === "copied" ? "Copiado" : state === "failed" ? "No se copió" : "Copiar"}
      </span>
    </button>
  );
}

function CopyIcon() {
  return (
    <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden focusable="false">
      <rect x="9" y="9" width="11" height="11" rx="2" />
      <path d="M5 15V5a2 2 0 0 1 2-2h8" />
    </svg>
  );
}

function CheckMark() {
  return (
    <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden focusable="false">
      <path d="m5 12 5 5 9-10" />
    </svg>
  );
}
