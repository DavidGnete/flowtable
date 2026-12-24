import type { Metadata } from "next";

import { StoresScreen } from "@/components/panel/StoresScreen";

export const metadata: Metadata = { title: "Mis locales" };

export default function PanelHome() {
  return (
    <main className="mx-auto w-full max-w-2xl px-4 py-8">
      <StoresScreen />
    </main>
  );
}
