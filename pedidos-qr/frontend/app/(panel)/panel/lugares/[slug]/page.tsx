import type { Metadata } from "next";

import { OwnerPage } from "@/components/editor/OwnerPage";

export const metadata: Metadata = { title: "Tu lugar" };

// Panel del dueño, estilo Luma (contracts.md N2.6).
export default function Page({ params }: PageProps<"/panel/lugares/[slug]">) {
  return <OwnerPage kind="place" params={params} />;
}
