import type { Metadata } from "next";

export const metadata: Metadata = {
  title: { default: "Panel", template: "%s · Panel" },
  robots: { index: false, follow: false },
};

// Panel del dueño: tokens --p-* fijos, letra Archivo (la del layout raíz) y
// números tabulares en precios y tiempos.
export default function PanelLayout({ children }: LayoutProps<"/panel">) {
  return <div className="min-h-dvh bg-p-background font-sans text-p-text tabular-nums">{children}</div>;
}
