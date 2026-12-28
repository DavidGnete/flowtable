"use client";

// Parte interactiva de la barra de persona de prueba: el menú para cambiar.
// Al elegir, guarda la cookie dev_person y recarga la página, para que tanto
// lo que pinta el servidor como lo que pide el navegador use la persona nueva.
// También lleva enlaces de prueba (Inicio, Publicar, Mi panel y, si es admin,
// Admin) para moverse entre pantallas.

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useId, useRef, useState } from "react";

import { activeDevLink, saveDevPersonCookie, type DevNavLink, type DevPerson } from "@/lib/dev/person";

export function PersonMenu({
  persons,
  current,
  unavailable,
  links,
}: {
  persons: DevPerson[];
  current: DevPerson | null;
  unavailable: boolean;
  links: DevNavLink[];
}) {
  const [open, setOpen] = useState(false);
  const active = activeDevLink(links, usePathname() ?? "");
  const menuId = useId();
  const rootRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: PointerEvent) => {
      if (!rootRef.current?.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    document.addEventListener("pointerdown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("pointerdown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  function choose(person: DevPerson | null) {
    saveDevPersonCookie(person?.id ?? null);
    setOpen(false);
    window.location.reload();
  }

  return (
    <div
      ref={rootRef}
      role="region"
      aria-label="Persona de prueba"
      className="relative z-40 bg-[#17231F] text-[15px] leading-snug text-white"
    >
      {/* Celular: fila 1 con la persona; fila 2 con los enlaces y "Cambiar".
          Pantallas anchas: todo en una fila. */}
      <div className="mx-auto flex w-full max-w-6xl flex-wrap items-center gap-x-4 px-5 py-1">
        <div className="flex min-h-11 min-w-0 basis-full items-center gap-3 md:basis-auto">
          <span className="flex-none rounded-full bg-[#F2B705] px-2 py-0.5 text-[15px] font-bold text-[#17231F]">Prueba</span>
          {unavailable ? (
            <span>No pudimos cargar las personas de prueba. Revisa que la API esté en modo de desarrollo.</span>
          ) : persons.length === 0 ? (
            <span>No hay personas de prueba. Corre make seed.</span>
          ) : current ? (
            <span className="min-w-0 truncate">
              Estás como: <strong>{current.name}</strong>
            </span>
          ) : (
            <span className="min-w-0">Elige con qué persona de prueba quieres entrar</span>
          )}
        </div>
        <div className="flex min-w-0 flex-1 items-center justify-between gap-2 md:justify-end">
          {links.length > 0 ? (
            <nav aria-label="Pantallas de prueba" className="-ml-1.5 min-w-0">
              <ul className="m-0 flex list-none flex-wrap p-0">
                {links.map((l) => (
                  <li key={l.href}>
                    <Link
                      href={l.href}
                      aria-current={active === l.href ? "page" : undefined}
                      className={`inline-flex min-h-11 items-center rounded-[10px] px-1.5 text-[15px] text-white underline-offset-4 hover:underline ${
                        active === l.href ? "font-bold underline" : ""
                      }`}
                    >
                      {l.label}
                    </Link>
                  </li>
                ))}
              </ul>
            </nav>
          ) : null}
          {!unavailable && persons.length > 0 ? (
            <button
              type="button"
              aria-haspopup="true"
              aria-expanded={open}
              aria-controls={menuId}
              onClick={() => setOpen((v) => !v)}
              className="inline-flex min-h-11 flex-none cursor-pointer items-center rounded-[10px] border border-white/60 px-2.5 font-bold text-white hover:bg-white/10"
            >
              {current ? "Cambiar" : "Elegir persona"}
            </button>
          ) : null}
        </div>
      </div>

      {open ? (
        <div
          id={menuId}
          className="absolute top-full right-5 mt-1 w-[min(92vw,320px)] rounded-[14px] bg-white p-1.5 text-[#17231F] shadow-[0_10px_30px_rgba(0,0,0,0.25)]"
        >
          <ul className="m-0 list-none p-0">
            {persons.map((p) => {
              const active = current?.id === p.id;
              return (
                <li key={p.id}>
                  <button
                    type="button"
                    aria-current={active ? "true" : undefined}
                    onClick={() => choose(p)}
                    className={`flex min-h-11 w-full cursor-pointer items-center justify-between gap-3 rounded-[10px] px-3 text-left text-base hover:bg-[#E3EEE8] ${active ? "font-bold" : ""}`}
                  >
                    <span>{p.name}</span>
                    {p.isAdmin ? (
                      <span className="rounded-full bg-[#E3EEE8] px-2 text-[15px] text-[#0B5D4B]">Admin</span>
                    ) : null}
                  </button>
                </li>
              );
            })}
            {current ? (
              <li className="mt-1 border-t border-[#E3EEE8] pt-1">
                <button
                  type="button"
                  onClick={() => choose(null)}
                  className="flex min-h-11 w-full cursor-pointer items-center rounded-[10px] px-3 text-left text-base text-[#44534D] hover:bg-[#E3EEE8]"
                >
                  Salir (sin persona)
                </button>
              </li>
            ) : null}
          </ul>
        </div>
      ) : null}
    </div>
  );
}
