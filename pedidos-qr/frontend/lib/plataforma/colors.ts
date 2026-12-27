// Color de la página de un lugar o evento (docs/diseno/DISENO.md, "Color de
// cada lugar"). Lista cerrada: todos cumplen el contraste mínimo de lectura.

import type { PageColor } from "./types";

export type PageTheme = {
  /** Fondo de toda la página. */
  bg: string;
  /** Texto sobre el fondo. */
  text: string;
  /** Botón principal ("Escribir al lugar"). */
  buttonBg: string;
  buttonText: string;
  /** Mapa ilustrado de "Cómo llegar": fondo, zona verde y marcador. */
  mapBg: string;
  mapPark: string;
  pin: string;
};

const DARK_TEXT = "#17231F";

export const PAGE_THEMES: Record<PageColor, PageTheme> = {
  green: {
    bg: "#0B5D4B",
    text: "#FFFFFF",
    buttonBg: "#F2B705",
    buttonText: DARK_TEXT,
    mapBg: "#DCEDE4",
    mapPark: "#A9CDB4",
    pin: "#0B5D4B",
  },
  wine: {
    bg: "#7A1F2B",
    text: "#FFFFFF",
    buttonBg: "#F2B705",
    buttonText: DARK_TEXT,
    mapBg: "#F3DAD6",
    mapPark: "#E3B9B3",
    pin: "#7A1F2B",
  },
  blue: {
    bg: "#1F4FA3",
    text: "#FFFFFF",
    buttonBg: "#F2B705",
    buttonText: DARK_TEXT,
    mapBg: "#DCE5F5",
    mapPark: "#A9CDB4",
    pin: "#1F4FA3",
  },
  yellow: {
    bg: "#F7D560",
    text: DARK_TEXT,
    buttonBg: DARK_TEXT,
    buttonText: "#FFFFFF",
    mapBg: "#FFF6D6",
    mapPark: "#A9CDB4",
    pin: "#C8372D",
  },
  sky: {
    bg: "#BFE0EA",
    text: DARK_TEXT,
    buttonBg: DARK_TEXT,
    buttonText: "#FFFFFF",
    mapBg: "#EEF7FA",
    mapPark: "#A9CDB4",
    pin: "#C8372D",
  },
};

/** Tema del color; si llega un valor fuera de la lista, el verde. */
export function pageTheme(color: string): PageTheme {
  return PAGE_THEMES[color as PageColor] ?? PAGE_THEMES.green;
}

/** Color de cada lugar como punto del mapa de la ciudad (sobre fondo claro). */
export function pointColor(color: string): string {
  const theme = pageTheme(color);
  // Los colores claros no se ven sobre el mapa: se usa su marcador.
  return theme.text === DARK_TEXT ? theme.pin : theme.bg;
}

/** Colores fijos de las pantallas generales (inicio, ciudad, descubrir). */
export const UI = {
  text: DARK_TEXT,
  muted: "#44534D",
  green: "#0B5D4B",
  soft: "#E3EEE8",
  red: "#B02C23",
  yellow: "#F2B705",
  sky: "#BFE0EA",
} as const;
