import type { Metadata } from "next";
import { Suspense } from "react";

import { CatalogScreen } from "@/components/panel/CatalogScreen";
import { SlugPage } from "@/components/panel/SlugPage";
import { Loading } from "@/components/panel/feedback";

export const metadata: Metadata = { title: "Catálogo" };

export default function CatalogPage({ params }: PageProps<"/panel/[slug]/catalogo">) {
  return (
    <Suspense fallback={<Loading />}>
      <SlugPage params={params} Screen={CatalogScreen} />
    </Suspense>
  );
}
