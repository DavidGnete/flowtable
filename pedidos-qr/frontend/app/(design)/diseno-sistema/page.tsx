import type { Metadata } from "next";

import { Showcase } from "./Showcase";

// Muestra del sistema visual para revisión interna. No se indexa.
export const metadata: Metadata = {
  title: "Sistema visual · Pedidos QR",
  robots: { index: false, follow: false },
};

export default function DesignSystemPage() {
  return <Showcase />;
}
