import { Atkinson_Hyperlegible, Gabarito } from "next/font/google";

// Letras de las pantallas públicas (docs/diseno/DISENO.md): Gabarito en
// títulos y precios, Atkinson Hyperlegible en textos. Solo las carga el layout
// de (publico): el menú digital y el panel conservan las suyas.

export const gabarito = Gabarito({
  variable: "--font-gabarito",
  subsets: ["latin"],
  weight: ["700", "800"],
});

export const atkinson = Atkinson_Hyperlegible({
  variable: "--font-atkinson",
  subsets: ["latin"],
  weight: ["400", "700"],
});

/** Clase para títulos y precios. */
export const TITLE_FONT = "font-(family-name:--font-gabarito)";
/** Clase para textos. */
export const BODY_FONT = "font-(family-name:--font-atkinson)";
