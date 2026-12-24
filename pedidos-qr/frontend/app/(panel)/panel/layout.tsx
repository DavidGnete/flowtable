import type { Metadata } from "next";

export const metadata: Metadata = {
  title: { default: "Panel", template: "%s · Panel" },
  robots: { index: false, follow: false },
};

// Panel del dueño: ámbito ui-panel (neutros cálidos, un solo acento: la tinta),
// letra Archivo (la del layout raíz) y números tabulares en precios y tiempos.
export default function PanelLayout({ children }: LayoutProps<"/panel">) {
  return <div className="ui-panel min-h-dvh bg-ui-bg font-sans text-ui-text tabular-nums">{children}</div>;
}
