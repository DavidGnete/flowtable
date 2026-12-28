import type { Metadata } from "next";

import { PersonBar } from "@/components/dev/PersonBar";
import { MyItems } from "@/components/editor/MyItems";
import { StoresScreen } from "@/components/panel/StoresScreen";
import { atkinson, BODY_FONT, gabarito } from "@/components/plataforma/fonts";

export const metadata: Metadata = { title: "Mis locales" };

export default function PanelHome() {
  return (
    <>
      <PersonBar />
      <main className="mx-auto w-full max-w-2xl px-4 py-10 sm:px-6 sm:py-14">
        {/* Plataforma (N2): lo que la persona publicó. Usa las letras de la plataforma. */}
        <div className={`${gabarito.variable} ${atkinson.variable} ${BODY_FONT} mb-14`}>
          <MyItems />
        </div>
        <StoresScreen />
      </main>
    </>
  );
}
