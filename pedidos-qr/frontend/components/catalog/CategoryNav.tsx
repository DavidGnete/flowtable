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
      className="sticky top-0 z-10 flex gap-2 overflow-x-auto border-b border-t-border bg-t-background px-4 py-2 [scrollbar-width:none]"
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
            className={`min-h-11 shrink-0 rounded-t px-4 text-[15px] font-semibold whitespace-nowrap ${
              isActive ? "bg-t-brand text-t-on-brand" : "border border-t-border bg-t-surface text-t-text"
            }`}
          >
            {c.name}
          </button>
        );
      })}
    </nav>
  );
}
