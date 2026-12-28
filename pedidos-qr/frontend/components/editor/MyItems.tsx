"use client";

// "Tus lugares y eventos" arriba de /panel (contracts.md N2.6): lo que la
// persona creó en /publicar, con su estado. "Mis locales" del menú digital
// sigue debajo, sin cambios.

import Link from "next/link";
import { useEffect, useState } from "react";

import { PlacePhoto } from "@/components/plataforma/basics";
import { TITLE_FONT } from "@/components/plataforma/fonts";
import { listMyEvents, listMyPlaces } from "@/lib/editor/api";
import { editorErrorText } from "@/lib/editor/errors";
import { statusColors, statusLabel } from "@/lib/editor/preview";
import type { EditableStatus, MyEvent, MyPlace } from "@/lib/editor/types";
import { pageTheme } from "@/lib/plataforma/colors";
import { formatEventMoment } from "@/lib/plataforma/time";

type Row = {
  key: string;
  href: string;
  name: string;
  meta: string;
  status: EditableStatus;
  ended: boolean;
  photo: MyPlace["photo"];
  color: string;
  updatedAt: string;
};

function rows(places: MyPlace[], events: MyEvent[], now: Date): Row[] {
  const p: Row[] = places.map((x) => ({
    key: `p-${x.id}`,
    href: `/panel/lugares/${encodeURIComponent(x.slug)}`,
    name: x.name,
    meta: `${x.type.name} en ${x.city.name}`,
    status: x.status,
    ended: false,
    photo: x.photo,
    color: x.color,
    updatedAt: x.updatedAt,
  }));
  const e: Row[] = events.map((x) => ({
    key: `e-${x.id}`,
    href: `/panel/eventos/${encodeURIComponent(x.slug)}`,
    name: x.title,
    meta: [
      x.startsAt && x.timezone ? formatEventMoment(x.startsAt, x.timezone, now) : "Evento",
      x.locationKind === "virtual" ? "Virtual" : x.city.name,
    ]
      .filter(Boolean)
      .join(" · "),
    status: x.status,
    ended: x.ended === true,
    photo: x.photo,
    color: x.color,
    updatedAt: x.updatedAt,
  }));
  return [...p, ...e].sort((a, b) => b.updatedAt.localeCompare(a.updatedAt));
}

export function MyItems() {
  const [state, setState] = useState<{ rows: Row[] | null; error: string | null }>({ rows: null, error: null });

  useEffect(() => {
    let alive = true;
    Promise.all([listMyPlaces(), listMyEvents()]).then(
      ([places, events]) => alive && setState({ rows: rows(places, events, new Date()), error: null }),
      (err: unknown) => alive && setState({ rows: null, error: editorErrorText(err) }),
    );
    return () => {
      alive = false;
    };
  }, []);

  return (
    <section aria-labelledby="tus-lugares" className="flex flex-col gap-5 text-[17px] text-[#17231F]">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div className="flex flex-col gap-1">
          <h2 id="tus-lugares" className={`${TITLE_FONT} m-0 text-[32px] leading-tight font-extrabold`}>
            Tus lugares y eventos
          </h2>
          <p className="m-0 text-[17px] text-[#44534D]">Tus páginas en la plataforma. Publicar es gratis.</p>
        </div>
        <Link
          href="/publicar"
          className="inline-flex min-h-12 items-center rounded-[14px] bg-[#0B5D4B] px-5 text-base font-bold text-white no-underline focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-[#17231F]"
        >
          Publicar un lugar o evento
        </Link>
      </div>

      {state.error ? (
        <p role="status" className="m-0 rounded-[14px] bg-[#FFF6D6] px-4 py-3 text-base">
          {state.error}
        </p>
      ) : state.rows === null ? (
        <p className="m-0 text-base text-[#44534D]">Cargando…</p>
      ) : state.rows.length === 0 ? (
        <p className="m-0 rounded-[14px] border-2 border-dashed border-[#D9DEDA] px-4 py-5 text-base">
          Todavía no tienes lugares ni eventos. Publica el primero: solo necesitas un nombre, una foto y la dirección.
        </p>
      ) : (
        <ul className="m-0 grid list-none grid-cols-1 gap-3 p-0 sm:grid-cols-2">
          {state.rows.map((r) => {
            const c = statusColors(r.status);
            return (
              <li key={r.key} className="min-w-0">
                <Link
                  href={r.href}
                  className="group flex min-h-[88px] items-center gap-3.5 rounded-[18px] border border-[#D9DEDA] bg-white p-3 text-[#17231F] no-underline hover:border-[#17231F]/40 focus-visible:outline-3 focus-visible:outline-offset-2 focus-visible:outline-[#17231F]"
                >
                  <PlacePhoto photo={r.photo} fallback={pageTheme(r.color).bg} className="size-[72px] flex-none rounded-[14px]" />
                  <span className="flex min-w-0 flex-1 flex-col gap-1">
                    <strong className={`${TITLE_FONT} truncate text-[18px] leading-tight group-hover:underline`}>
                      {r.name}
                    </strong>
                    <span className="truncate text-[15px] text-[#44534D]">{r.meta}</span>
                    <span className="flex flex-wrap gap-1.5">
                      <span
                        className="rounded-full px-2.5 text-[15px] font-bold"
                        style={{ backgroundColor: c.bg, color: c.text }}
                      >
                        {statusLabel(r.status)}
                      </span>
                      {r.ended ? (
                        <span className="rounded-full bg-[#17231F] px-2.5 text-[15px] font-bold text-white">Ya pasó</span>
                      ) : null}
                    </span>
                  </span>
                </Link>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
