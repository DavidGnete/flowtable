import { notFound } from "next/navigation";
import { Suspense } from "react";

import { SLUG } from "@/lib/plataforma/api.server";
import type { EditableKind } from "@/lib/editor/types";

import { OwnerScreen } from "./OwnerScreen";

const Loading = () => <p className="m-0 px-5 py-10 text-lg">Cargando…</p>;

async function SlugOwner({ kind, params }: { kind: EditableKind; params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  if (!SLUG.test(slug)) notFound();
  // OwnerScreen lee ?publicado= y ?editar= (useSearchParams): va en su propio Suspense.
  return (
    <Suspense fallback={<Loading />}>
      <OwnerScreen kind={kind} slug={slug} />
    </Suspense>
  );
}

/** Página del panel de un lugar o un evento: lee el slug dentro de un Suspense (cacheComponents). */
export function OwnerPage({ kind, params }: { kind: EditableKind; params: Promise<{ slug: string }> }) {
  return (
    <Suspense fallback={<Loading />}>
      <SlugOwner kind={kind} params={params} />
    </Suspense>
  );
}
