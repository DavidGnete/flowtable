"use client";

import { useEffect, useRef, useState } from "react";

import type { Category } from "@/lib/catalog/types";

export function sectionId(categoryId: string): string {
  return `cat-${categoryId}`;
}

/** Categorías fijas arriba al desplazar; resalta la que estás viendo. */
export function CategoryNav({ categories }: { categories: Category[] }) {
  const [active, setActive] = useState(categories[0]?.id ?? "");
  const navRef = useRef<HTMLElement>(null);

  useEffect(() => {
    const sections = categories
      .map((c) => document.getElementById(sectionId(c.id)))
      .filter((el): el is HTMLElement => el !== null);
    const obs = new IntersectionObserver(
      (entries) => {
        const top = entries
          .filter((e) => e.isIntersecting)
          .sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top)[0];
        if (top) setActive(top.target.id.replace(/^cat-/, ""));
      },
      // Cuenta como "activa" la sección que cruza la franja superior.
      { rootMargin: "-72px 0px -65% 0px" },
    );
    sections.forEach((s) => obs.observe(s));
    return () => obs.disconnect();
  }, [categories]);

  // Mantiene visible la categoría activa dentro de la barra horizontal.
  useEffect(() => {
    const nav = navRef.current;
    const chip = nav?.querySelector<HTMLElement>(`[data-id="${active}"]`);
    if (nav && chip) {
      nav.scrollTo({ left: chip.offsetLeft - nav.clientWidth / 2 + chip.clientWidth / 2 });
    }
  }, [active]);

  if (categories.length < 2) return null;

  return (
    <nav
      ref={navRef}
      aria-label="Categorías"
      className="sticky top-0 z-10 flex gap-2 overflow-x-auto border-b border-ui-border bg-ui-bg/95 px-4 py-2.5 backdrop-blur-md [scrollbar-width:none]"
    >
      {categories.map((c) => {
        const isActive = c.id === active;
        return (
          <button
            key={c.id}
            type="button"
            data-id={c.id}
            aria-current={isActive ? "true" : undefined}
            onClick={() => {
              setActive(c.id);
              document.getElementById(sectionId(c.id))?.scrollIntoView({ block: "start" });
            }}
            className={`min-h-11 shrink-0 rounded-ui px-4 text-[15px] font-semibold whitespace-nowrap transition-colors focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-ui-text ${
              isActive
                ? "bg-ui-accent text-ui-on-accent"
                : "border border-ui-border bg-ui-surface text-ui-text hover:bg-ui-subtle"
            }`}
          >
            {c.name}
          </button>
        );
      })}
    </nav>
  );
}
