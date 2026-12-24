import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";

import { PrintScreen } from "@/components/panel/PrintScreen";
import { Loading } from "@/components/panel/feedback";
import { isValidSlug } from "@/lib/panel/labels";

export const metadata: Metadata = { title: "Imprimir QR" };

type Props = PageProps<"/panel/[slug]/qr/imprimir">;

export default function PrintPage({ params, searchParams }: Props) {
  return (
    <Suspense fallback={<Loading />}>
      <PrintInner params={params} searchParams={searchParams} />
    </Suspense>
  );
}

async function PrintInner({ params, searchParams }: Props) {
  const { slug } = await params;
  if (!isValidSlug(slug)) notFound();
  const { id } = await searchParams;
  // ?id=<uuid> imprime solo ese punto; sin id, todos los activos.
  const only = typeof id === "string" && /^[0-9a-fA-F-]{36}$/.test(id) ? id : null;
  return <PrintScreen slug={slug} only={only} />;
}
