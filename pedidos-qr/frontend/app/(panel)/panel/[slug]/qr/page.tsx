import type { Metadata } from "next";
import { Suspense } from "react";

import { PointsScreen } from "@/components/panel/PointsScreen";
import { SlugPage } from "@/components/panel/SlugPage";
import { Loading } from "@/components/panel/feedback";

export const metadata: Metadata = { title: "Puntos QR" };

export default function PointsPage({ params }: PageProps<"/panel/[slug]/qr">) {
  return (
    <Suspense fallback={<Loading />}>
      <SlugPage params={params} Screen={PointsScreen} />
    </Suspense>
  );
}
