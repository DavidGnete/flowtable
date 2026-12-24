"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect } from "react";

import { getStore } from "@/lib/panel/api";
import { STORE_CHANGED } from "@/lib/panel/events";
import { useResource } from "@/lib/panel/use-resource";

export function panelLinks(slug: string) {
  const base = `/panel/${slug}`;
  return [
    { href: base, label: "Inicio" },
    { href: `${base}/caja`, label: "Caja" },
    { href: `${base}/catalogo`, label: "Catálogo" },
    { href: `${base}/qr`, label: "Puntos QR" },
    { href: `${base}/diseno`, label: "Diseño" },
    { href: `${base}/ajustes`, label: "Ajustes" },
  ];
}

export function PanelNav({ slug }: { slug: string }) {
  const pathname = usePathname();
  const store = useResource(`nav:${slug}`, () => getStore(slug));
  const links = panelLinks(slug);
  const { reload } = store;

  // Inicio y Ajustes avisan cuando cambian el nombre o abren/cierran el local.
  useEffect(() => {
    window.addEventListener(STORE_CHANGED, reload);
    return () => window.removeEventListener(STORE_CHANGED, reload);
  }, [reload]);

  return (
    <header className="border-b-2 border-p-border bg-p-surface print:hidden">
      <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-x-4 gap-y-1 px-4 py-2">
        <Link href="/panel" className="min-h-11 content-center text-sm text-p-muted underline">
          Mis locales
        </Link>
        <span className="font-bold">{store.data?.name ?? " "}</span>
        {store.data && (
          <span
            className={`rounded-full border-2 px-2 text-sm font-semibold ${
              store.data.isOpen ? "border-p-ready text-p-ready" : "border-p-alert text-p-alert"
            }`}
          >
            {store.data.isOpen ? "Abierto" : "Cerrado"}
          </span>
        )}
      </div>
      <nav aria-label="Secciones del panel" className="mx-auto max-w-6xl overflow-x-auto px-2">
        <ul className="flex gap-1">
          {links.map((l) => {
            const active =
              l.href === `/panel/${slug}` ? pathname === l.href : pathname.startsWith(l.href);
            return (
              <li key={l.href}>
                <Link
                  href={l.href}
                  aria-current={active ? "page" : undefined}
                  className={`flex min-h-11 items-center px-3 font-semibold whitespace-nowrap ${
                    active ? "border-b-4 border-p-action" : "border-b-4 border-transparent text-p-muted"
                  }`}
                >
                  {l.label}
                </Link>
              </li>
            );
          })}
        </ul>
      </nav>
    </header>
  );
}
