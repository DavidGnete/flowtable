import type { Metadata, Viewport } from "next";

import { archivo } from "@/lib/fonts";

import "./globals.css";

export const metadata: Metadata = {
  title: "Pedidos QR",
  description: "Pide y paga desde tu celular.",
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
