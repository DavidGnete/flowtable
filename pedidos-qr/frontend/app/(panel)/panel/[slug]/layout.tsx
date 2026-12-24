import { Suspense } from "react";

import { PanelNav } from "@/components/panel/PanelNav";
import { SlugPage } from "@/components/panel/SlugPage";

export default function StoreLayout({ children, params }: LayoutProps<"/panel/[slug]">) {
  return (
    <>
      <Suspense fallback={<div className="h-14 border-b-2 border-p-border bg-p-surface print:hidden" />}>
        <SlugPage params={params} Screen={PanelNav} />
      </Suspense>
      <main className="mx-auto w-full max-w-6xl px-4 py-6 print:max-w-none print:p-0">{children}</main>
    </>
  );
}
