import type { CSSProperties } from "react";

import type { Theme } from "@/lib/catalog/types";

import presets from "./presets.json";

// El servidor ya valida el tema (backend/internal/tenant/theme). Aquí se
// valida otra vez antes de escribirlo en un atributo style: si un valor no
// es #rrggbb o una opción conocida, se usa el del preset "vitrina".

const HEX = /^#[0-9a-f]{6}$/;
const fallback = presets.vitrina;

const radius: Record<string, string> = { recto: "2px", suave: "10px", redondo: "20px" };

// Variables que define lib/fonts.ts con next/font.
const fontPairs: Record<string, { title: string; body: string }> = {
  editorial: { title: "var(--font-fraunces)", body: "var(--font-work-sans)" },
  cercana: { title: "var(--font-bricolage)", body: "var(--font-figtree)" },
  directa: { title: "var(--font-archivo)", body: "var(--font-archivo)" },
};

function hex(value: string, fb: string): string {
  return HEX.test(value) ? value : fb;
}

/** Variables --t-* para el contenedor del cliente. */
export function themeStyle(theme: Theme): CSSProperties {
  const fonts = fontPairs[theme.font] ?? fontPairs.directa;
  const vars: Record<string, string> = {
    "--t-brand": hex(theme.brand, fallback.brand),
    "--t-on-brand": hex(theme.onBrand, fallback.onBrand),
    "--t-background": hex(theme.background, fallback.background),
    "--t-surface": hex(theme.surface, fallback.surface),
    "--t-text": hex(theme.text, fallback.text),
    "--t-muted": hex(theme.muted, fallback.muted),
    "--t-border": hex(theme.border, fallback.border),
    "--t-radius": radius[theme.radius] ?? radius.suave,
    "--t-font-title": `${fonts.title}, system-ui, sans-serif`,
    "--t-font-body": `${fonts.body}, system-ui, sans-serif`,
  };
  return vars as CSSProperties;
}

/** Layout seguro: si llega algo desconocido, "carta" (nunca imágenes de relleno). */
export function safeLayout(layout: string): Theme["layout"] {
  return layout === "fotos" || layout === "lista" ? layout : "carta";
}
