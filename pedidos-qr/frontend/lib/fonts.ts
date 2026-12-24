import { Archivo, Bricolage_Grotesque, Figtree, Fraunces, Work_Sans } from "next/font/google";

// Pares de letras del tema (docs/DISENO.md, "Letras"). Cada una solo define
// una variable CSS; el navegador descarga únicamente la que el tema usa.
// preload: false para no precargar letras que el local no usa (LCP).

export const archivo = Archivo({ variable: "--font-archivo", subsets: ["latin"] });

const fraunces = Fraunces({ variable: "--font-fraunces", subsets: ["latin"], preload: false });
const workSans = Work_Sans({ variable: "--font-work-sans", subsets: ["latin"], preload: false });
const bricolage = Bricolage_Grotesque({
  variable: "--font-bricolage",
  subsets: ["latin"],
  preload: false,
});
const figtree = Figtree({ variable: "--font-figtree", subsets: ["latin"], preload: false });

/** Clases que definen las variables de todos los pares, para el contenedor del cliente. */
export const themeFontVariables = [fraunces, workSans, bricolage, figtree]
  .map((f) => f.variable)
  .join(" ");
