import type { Metadata } from "next";
import { Suspense } from "react";

import { DesignScreen } from "@/components/panel/DesignScreen";
import { SlugPage } from "@/components/panel/SlugPage";
import { Loading } from "@/components/panel/feedback";

export const metadata: Metadata = { title: "Diseño" };

export default function DesignPage({ params }: PageProps<"/panel/[slug]/diseno">) {
  return (
    <Suspense fallback={<Loading />}>
      <SlugPage params={params} Screen={DesignScreen} />
    </Suspense>
  );
}
