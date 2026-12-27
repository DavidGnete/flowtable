import type { Metadata, Viewport } from "next";

import { archivo } from "@/lib/fonts";

import "./globals.css";

export const metadata: Metadata = {
  title: process.env.NEXT_PUBLIC_PLATFORM_NAME ?? "[Nombre]",
  description: "Restaurantes, hoteles, sitios turísticos y eventos de cada ciudad y pueblo de Colombia.",
};

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html lang="es-CO" data-scroll-behavior="smooth" className={`${archivo.variable} h-full antialiased`}>
      <body className="min-h-full font-sans">{children}</body>
    </html>
  );
}
