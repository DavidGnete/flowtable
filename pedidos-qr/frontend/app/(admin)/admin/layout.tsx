import type { Metadata } from "next";

import { PersonBar } from "@/components/dev/PersonBar";
import { SiteHeader } from "@/components/plataforma/basics";
import { atkinson, BODY_FONT, gabarito } from "@/components/plataforma/fonts";

export const metadata: Metadata = {
  title: "Administración",
  robots: { index: false, follow: false },
};

// /admin: administración de la plataforma (contracts.md N2.5 y N2.6). Usa las
// letras y colores de las pantallas públicas (docs/diseno/DISENO.md).
export default function AdminLayout({ children }: LayoutProps<"/admin">) {
  return (
    <div
      className={`${gabarito.variable} ${atkinson.variable} ${BODY_FONT} flex min-h-dvh flex-col bg-[#F6F9F7] text-[17px] text-[#17231F]`}
    >
      <PersonBar />
      <SiteHeader />
      {children}
    </div>
  );
}
