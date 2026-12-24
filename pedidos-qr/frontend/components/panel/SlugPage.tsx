import { notFound } from "next/navigation";
import type { ComponentType } from "react";

import { isValidSlug } from "@/lib/panel/labels";

/**
 * Lee el slug de la ruta (dentro de un Suspense, como pide cacheComponents)
 * y muestra la pantalla del local.
 */
export async function SlugPage({
  params,
  Screen,
}: {
  params: Promise<{ slug: string }>;
  Screen: ComponentType<{ slug: string }>;
}) {
  const { slug } = await params;
  if (!isValidSlug(slug)) notFound();
  return <Screen slug={slug} />;
}
