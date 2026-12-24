import type { Metadata } from "next";
import { Suspense } from "react";

import { CashierScreen } from "@/components/panel/CashierScreen";
import { SlugPage } from "@/components/panel/SlugPage";
import { Loading } from "@/components/panel/feedback";

export const metadata: Metadata = { title: "Caja" };

export default function CashierPage({ params }: PageProps<"/panel/[slug]/caja">) {
  return (
    <Suspense fallback={<Loading />}>
      <SlugPage params={params} Screen={CashierScreen} />
    </Suspense>
  );
}
