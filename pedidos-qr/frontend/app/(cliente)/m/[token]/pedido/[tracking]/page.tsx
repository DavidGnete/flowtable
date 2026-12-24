import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";

import { TrackingView } from "@/components/tracking/TrackingView";
import { themeFontVariables } from "@/lib/fonts";
import { getTracking } from "@/lib/orders/api.server";
import { themeStyle } from "@/lib/theme/style";

export const metadata: Metadata = {
  title: "Tu pedido",
  robots: { index: false, follow: false },
};

export default function TrackingPage({ params }: PageProps<"/m/[token]/pedido/[tracking]">) {
  // El estado cambia todo el tiempo: se pide en cada visita, detrás del
  // esqueleto de carga, y luego se actualiza en vivo (SSE).
  return (
    <Suspense fallback={<TrackingSkeleton />}>
      <Tracking params={params} />
    </Suspense>
  );
}

async function Tracking({
  params,
}: {
  params: PageProps<"/m/[token]/pedido/[tracking]">["params"];
}) {
  const { tracking } = await params;
  const result = await getTracking(tracking);
  if (result.kind === "not_found") notFound();

  return (
    // Mismo tema que el catálogo, aplicado en el servidor: sin parpadeo.
    <div
      style={themeStyle(result.tracking.theme)}
      className={`${themeFontVariables} ui-cliente font-t-body min-h-dvh bg-ui-bg text-ui-text`}
    >
      <TrackingView trackingToken={tracking} initial={result.tracking} />
    </div>
  );
}

// Aún no sabemos de qué local es: grises neutros con la forma del seguimiento.
function TrackingSkeleton() {
  return (
    <div aria-busy="true" className="mx-auto min-h-dvh max-w-md bg-[#f3f4f5] px-4 pt-10">
      <span className="sr-only">Cargando tu pedido…</span>
      <div className="mx-auto h-4 w-1/3 animate-pulse rounded bg-[#e2e5e8]" />
      <div className="mx-auto mt-6 h-24 w-1/2 animate-pulse rounded-2xl bg-[#e2e5e8]" />
      <div className="mt-8 h-40 animate-pulse rounded-2xl bg-[#e2e5e8]" />
      <div className="mt-6 h-24 animate-pulse rounded-2xl bg-[#e2e5e8]" />
    </div>
  );
}
