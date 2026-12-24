"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useRef } from "react";

import { Badge, cx } from "@/components/ui";
import { BackIcon } from "@/components/ui/icons";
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
  const navRef = useRef<HTMLUListElement>(null);

  // En celular las pestañas se desplazan de lado: deja visible la actual.
  useEffect(() => {
    navRef.current
      ?.querySelector<HTMLElement>('[aria-current="page"]')
      ?.scrollIntoView({ block: "nearest", inline: "nearest" });
  }, [pathname]);

  // Inicio y Ajustes avisan cuando cambian el nombre o abren/cierran el local.
  useEffect(() => {
    window.addEventListener(STORE_CHANGED, reload);
    return () => window.removeEventListener(STORE_CHANGED, reload);
  }, [reload]);

  return (
    <header className="border-b border-ui-border bg-ui-surface print:hidden">
      <div className="mx-auto flex max-w-6xl items-center justify-between gap-3 px-4 pt-3 sm:px-6">
        <div className="flex min-w-0 items-center gap-1">
          <Link
            href="/panel"
            className="-ml-2 inline-flex min-h-11 shrink-0 items-center gap-1 rounded-ui px-2 text-sm font-semibold text-ui-muted hover:text-ui-text"
          >
            <BackIcon width={16} height={16} />
            Mis locales
          </Link>
          <span aria-hidden className="text-ui-border">
            /
          </span>
          <span className="truncate px-1 font-ui-title text-lg font-bold">{store.data?.name ?? " "}</span>
        </div>
        {store.data && (
          <Badge tone={store.data.isOpen ? "ready" : "neutral"} className="shrink-0">
            {store.data.isOpen ? "Abierto" : "Cerrado"}
          </Badge>
        )}
      </div>
      <nav aria-label="Secciones del panel" className="mx-auto max-w-6xl px-2 sm:px-4">
        <ul ref={navRef} className="-mb-px flex gap-1 overflow-x-auto">
          {links.map((l) => {
            const active = l.href === `/panel/${slug}` ? pathname === l.href : pathname.startsWith(l.href);
            return (
              <li key={l.href}>
                <Link
                  href={l.href}
                  aria-current={active ? "page" : undefined}
                  className={cx(
                    "flex min-h-12 items-center border-b-2 px-3 font-semibold whitespace-nowrap transition-colors",
                    active
                      ? "border-ui-accent text-ui-text"
                      : "border-transparent text-ui-muted hover:text-ui-text",
                  )}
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
