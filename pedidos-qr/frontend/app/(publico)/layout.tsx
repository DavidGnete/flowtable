import { PersonBar } from "@/components/dev/PersonBar";
import { atkinson, BODY_FONT, gabarito } from "@/components/plataforma/fonts";

// Pantallas públicas de la plataforma: inicio, descubrir, ciudades, categorías
// y páginas de lugares y eventos. Las letras se cargan solo aquí: el menú
// digital (/m/...) y el panel no cambian. En desarrollo, arriba va la barra de
// persona de prueba (fuera de desarrollo no pinta nada).
export default function PublicLayout({ children }: { children: React.ReactNode }) {
  return (
    <div
      className={`${gabarito.variable} ${atkinson.variable} ${BODY_FONT} flex min-h-dvh flex-col bg-white text-[17px] text-[#17231F]`}
    >
      <PersonBar />
      {children}
    </div>
  );
}
