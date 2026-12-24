import type { Metadata } from "next";
import { Suspense } from "react";

import { SettingsScreen } from "@/components/panel/SettingsScreen";
import { SlugPage } from "@/components/panel/SlugPage";
import { Loading } from "@/components/panel/feedback";

export const metadata: Metadata = { title: "Ajustes" };

export default function SettingsPage({ params }: PageProps<"/panel/[slug]/ajustes">) {
  return (
    <Suspense fallback={<Loading />}>
      <SlugPage params={params} Screen={SettingsScreen} />
    </Suspense>
  );
}
