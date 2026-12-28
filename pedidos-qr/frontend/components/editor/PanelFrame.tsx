import type { ReactNode } from "react";

import { PersonBar } from "@/components/dev/PersonBar";
import { atkinson, BODY_FONT, gabarito } from "@/components/plataforma/fonts";

// Marco de /panel/lugares/... y /panel/eventos/...: la barra de la persona de
// prueba y las letras y colores de la plataforma (docs/diseno/DISENO.md),
// dentro del layout del panel, que no cambia.
export function PanelFrame({ children }: { children: ReactNode }) {
  return (
    <div
      className={`${gabarito.variable} ${atkinson.variable} ${BODY_FONT} flex min-h-dvh flex-col bg-[#F6F9F7] text-[17px] text-[#17231F] tabular-nums`}
    >
      <PersonBar />
      {children}
    </div>
  );
}
