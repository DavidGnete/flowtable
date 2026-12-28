import type { Metadata } from "next";

import { OwnerPage } from "@/components/editor/OwnerPage";

export const metadata: Metadata = { title: "Tu evento" };

// Panel del dueño, estilo Luma (contracts.md N2.6).
export default function Page({ params }: PageProps<"/panel/eventos/[slug]">) {
  return <OwnerPage kind="event" params={params} />;
}
