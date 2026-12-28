// Pantalla de /admin (contracts.md N2.6): pestañas Lugares, Eventos y
// Registro, filtros de estado y búsqueda como enlaces y formulario GET (sin
// JavaScript), lista con lo más reciente primero y acciones por fila.

import Link from "next/link";
import type { ReactNode } from "react";

import { PlacePhoto } from "@/components/plataforma/basics";
import { TITLE_FONT } from "@/components/plataforma/fonts";
import { devPersonsEnabled } from "@/lib/dev/person";
import { pageTheme } from "@/lib/plataforma/colors";

import type { AdminResult } from "./api.server";
import {
  actionSentence,
  deleteStopsMenu,
  adminHref,
  formatAdminDate,
  MAX_QUERY,
  rowActions,
  STATUS_FILTERS,
  statusBadge,
  TABS,
  totalPages,
  type AdminFilters,
  type StatusBadge,
} from "./filters";
import { ItemActions } from "./ItemActions";
import type { AdminAction, AdminItem } from "./types";

/** Título de /admin. La explicación solo la ve quien sí es admin. */
export function AdminHeader({ intro = false }: { intro?: boolean }) {
  return (
    <div className="flex flex-col gap-1.5">
      <h1 className={`${TITLE_FONT} m-0 text-[40px] leading-none font-extrabold tracking-[-0.5px]`}>Administración</h1>
      {intro ? (
        <p className="m-0 text-[17px] text-[#44534D]">
          Todo se publica sin aprobación. Aquí puedes ocultar, reactivar o eliminar lo que no cumpla las reglas.
        </p>
      ) : null}
    </div>
  );
}

export function AdminTabs({ filters }: { filters: AdminFilters }) {
  return (
    <nav aria-label="Secciones" className="flex gap-1 border-b border-[#D5E2DB]">
      {TABS.map((t) => {
        const active = t.id === filters.tab;
        return (
          <Link
            key={t.id}
            href={adminHref(filters, { tab: t.id })}
            aria-current={active ? "page" : undefined}
            className={`-mb-px inline-flex min-h-11 items-center border-b-[3px] px-3 text-[17px] font-bold no-underline ${
              active ? "border-[#0B5D4B] text-[#0B5D4B]" : "border-transparent text-[#44534D] hover:text-[#17231F]"
            }`}
          >
            {t.label}
          </Link>
        );
      })}
    </nav>
  );
}

export function AdminFiltersBar({ filters }: { filters: AdminFilters }) {
  return (
    <div className="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
      <ul aria-label="Filtrar por estado" className="m-0 flex list-none flex-wrap gap-2 p-0">
        {STATUS_FILTERS.map((s) => {
          const active = s.id === filters.status;
          return (
            <li key={s.id}>
              <Link
                href={adminHref(filters, { status: s.id })}
                aria-current={active ? "true" : undefined}
                className={`inline-flex min-h-11 items-center rounded-full px-4 text-base font-bold no-underline ${
                  active ? "bg-[#17231F] text-white" : "bg-[#E3EEE8] text-[#17231F] hover:bg-[#D5E2DB]"
                }`}
              >
                {s.label}
              </Link>
            </li>
          );
        })}
      </ul>
      <form action="/admin" method="get" role="search" className="flex gap-2">
        {filters.tab !== "lugares" ? <input type="hidden" name="tab" value={filters.tab} /> : null}
        {filters.status !== "todos" ? <input type="hidden" name="estado" value={filters.status} /> : null}
        <label htmlFor="admin-q" className="sr-only">
          Buscar por nombre
        </label>
        <input
          id="admin-q"
          type="search"
          name="q"
          defaultValue={filters.q}
          maxLength={MAX_QUERY}
          placeholder="Buscar por nombre"
          className="min-h-11 w-full rounded-[14px] border border-[#B8C9C0] bg-white px-4 text-base text-[#17231F] placeholder:text-[#5E6E67] md:w-72"
        />
        <button
          type="submit"
          className="min-h-11 cursor-pointer rounded-[14px] bg-[#0B5D4B] px-4 text-base font-bold text-white hover:bg-[#094D3E]"
        >
          Buscar
        </button>
      </form>
    </div>
  );
}

const TONES: Record<StatusBadge["tone"], string> = {
  green: "bg-[#DCEDE4] text-[#0B5D4B]",
  gray: "bg-[#ECEFED] text-[#44534D]",
  red: "bg-[#F8DEDB] text-[#9E2A21]",
  yellow: "bg-[#FCEFC4] text-[#6B5200]",
  dark: "bg-[#17231F] text-white",
};

function Badge({ badge }: { badge: StatusBadge }) {
  return (
    <span className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-[15px] font-bold ${TONES[badge.tone]}`}>
      {badge.label}
    </span>
  );
}

function ItemRow({ item }: { item: AdminItem }) {
  const can = rowActions(item);
  const badge = statusBadge(item);
  return (
    <li className="flex flex-col gap-3 rounded-[18px] border border-[#D5E2DB] bg-white p-4 md:flex-row md:items-center md:gap-4">
      <div className="flex min-w-0 flex-1 items-start gap-3.5">
        <PlacePhoto photo={item.photo} fallback={pageTheme("green").bg} className="size-16 flex-none rounded-[14px]" />
        <div className="flex min-w-0 flex-col gap-1">
          <div className="flex flex-wrap items-center gap-2">
            <strong className={`${TITLE_FONT} text-[19px] leading-tight font-bold break-words`}>{item.name}</strong>
            <Badge badge={badge} />
          </div>
          <span className="text-[15px] text-[#44534D]">
            {item.city.name} · {item.ownerName || "Sin dueño"}
          </span>
          <span className="text-[15px] text-[#44534D]">
            Actualizado el <time dateTime={item.updatedAt}>{formatAdminDate(item.updatedAt)}</time>
          </span>
          {item.moderationNote && item.status === "suspended" ? (
            <span className="text-[15px] text-[#9E2A21]">Motivo: {item.moderationNote}</span>
          ) : null}
          {can.view ? null : (
            <span className="text-[15px] text-[#5E6E67]">
              {item.deleted ? "Ya no es pública" : "Aún no es pública"}
            </span>
          )}
        </div>
      </div>
      {/* Acciones: en celular, el interruptor ocupa su propia línea y los
          botones van juntos debajo, siempre en el mismo orden. */}
      <ItemActions
        item={{
          kind: item.kind,
          id: item.id,
          name: item.name,
          menuEnabled: item.menuEnabled === true,
          stopsMenu: deleteStopsMenu(item),
        }}
        can={can}
      >
        {can.view ? (
          <a
            href={item.publicPath}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex min-h-11 items-center rounded-[14px] border border-[#B8C9C0] px-4 text-base font-bold text-[#17231F] no-underline hover:bg-[#E3EEE8]"
          >
            Ver
          </a>
        ) : null}
      </ItemActions>
    </li>
  );
}

export function ItemList({
  filters,
  result,
}: {
  filters: AdminFilters;
  result: { items: AdminItem[]; total: number };
}) {
  const { items, total } = result;
  const pages = totalPages(total);
  const what = filters.tab === "eventos" ? "eventos" : "lugares";
  if (items.length === 0) {
    return (
      <p className="m-0 rounded-[18px] bg-[#E3EEE8] p-6 text-[17px]">
        {filters.q ? `No encontramos ${what} con «${filters.q}».` : `No hay ${what} con este filtro.`}
      </p>
    );
  }
  return (
    <div className="flex flex-col gap-4">
      <p className="m-0 text-[15px] text-[#44534D]">
        {total === 1 ? "1 resultado" : `${total} resultados`}, lo más reciente primero
      </p>
      <ul className="m-0 flex list-none flex-col gap-3 p-0">
        {items.map((item) => (
          <ItemRow key={`${item.kind}-${item.id}`} item={item} />
        ))}
      </ul>
      {pages > 1 ? (
        <nav aria-label="Páginas" className="flex items-center justify-between gap-3">
          {filters.page > 1 ? (
            <PageLink href={adminHref(filters, { page: filters.page - 1 })}>Anterior</PageLink>
          ) : (
            <span />
          )}
          <span className="text-[15px] text-[#44534D]">
            Página {Math.min(filters.page, pages)} de {pages}
          </span>
          {filters.page < pages ? (
            <PageLink href={adminHref(filters, { page: filters.page + 1 })}>Siguiente</PageLink>
          ) : (
            <span />
          )}
        </nav>
      ) : null}
    </div>
  );
}

function PageLink({ href, children }: { href: string; children: ReactNode }) {
  return (
    <Link
      href={href}
      className="inline-flex min-h-11 items-center rounded-[14px] border border-[#B8C9C0] px-4 text-base font-bold text-[#17231F] no-underline hover:bg-[#E3EEE8]"
    >
      {children}
    </Link>
  );
}

export function ActionLog({ actions }: { actions: AdminAction[] }) {
  if (actions.length === 0) {
    return <p className="m-0 rounded-[18px] bg-[#E3EEE8] p-6 text-[17px]">Todavía no hay acciones registradas.</p>;
  }
  return (
    <ol className="m-0 flex list-none flex-col gap-3 p-0">
      {actions.map((a) => (
        <li key={a.id} className="flex flex-col gap-1 rounded-[18px] border border-[#D5E2DB] bg-white p-4">
          <span className="text-[17px]">
            <strong>{a.adminName || "Alguien de administración"}</strong> {actionSentence(a).replace(/^./, (c) => c.toLowerCase())}
          </span>
          {a.reason ? <span className="text-[17px] text-[#17231F]">Motivo: {a.reason}</span> : null}
          <time dateTime={a.createdAt} className="text-[15px] text-[#44534D]">
            {formatAdminDate(a.createdAt)}
          </time>
        </li>
      ))}
    </ol>
  );
}

/** Mensaje en lugar de la lista cuando no se pudo leer (sin persona, sin permiso o sin API). */
export function AdminNotice({ result }: { result: Exclude<AdminResult<unknown>, { kind: "ok" }> }) {
  if (result.kind === "forbidden") {
    return (
      <Notice title="Esta sección es solo para administradores">
        Tu cuenta no tiene permisos de administración.
      </Notice>
    );
  }
  if (result.kind === "no_person") {
    return (
      <Notice title="Esta sección es solo para administradores">
        {devPersonsEnabled()
          ? "Elige una persona de prueba con permisos de administración en la barra de arriba."
          : "Entra con una cuenta de administración para usar esta sección."}
      </Notice>
    );
  }
  return (
    <Notice title="No pudimos cargar la administración">
      La API no respondió. Intenta de nuevo en un momento.
    </Notice>
  );
}

function Notice({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section role="status" className="flex flex-col gap-2 rounded-[18px] bg-[#E3EEE8] p-6">
      <h2 className={`${TITLE_FONT} m-0 text-[26px] leading-tight font-bold`}>{title}</h2>
      <p className="m-0 text-[17px]">{children}</p>
    </section>
  );
}
