import { describe, expect, it } from "vitest";

import { adminErrorMessage } from "./api";
import {
  actionLabel,
  actionPath,
  actionSentence,
  actionTarget,
  adminHref,
  DEFAULT_FILTERS,
  deleteStopsMenu,
  formatAdminDate,
  itemsQuery,
  nameConfirmed,
  normalizeQuery,
  parseAdminFilters,
  reasonError,
  rowActions,
  sortRecent,
  statusBadge,
  totalPages,
} from "./filters";

describe("parseAdminFilters", () => {
  it("sin parámetros: lugares, todos, página 1", () => {
    expect(parseAdminFilters({})).toEqual(DEFAULT_FILTERS);
  });

  it("lee pestaña, estado, búsqueda y página", () => {
    expect(parseAdminFilters({ tab: "eventos", estado: "ocultos", q: "  Festival   de  cometas ", pagina: "3" })).toEqual({
      tab: "eventos",
      status: "ocultos",
      q: "Festival de cometas",
      page: 3,
    });
  });

  it("valores desconocidos vuelven al de por defecto", () => {
    expect(parseAdminFilters({ tab: "usuarios", estado: "raro", pagina: "-2" })).toEqual(DEFAULT_FILTERS);
    expect(parseAdminFilters({ pagina: "1.5" }).page).toBe(1);
    expect(parseAdminFilters({ pagina: "abc" }).page).toBe(1);
    expect(parseAdminFilters({ pagina: "999999" }).page).toBe(1);
  });

  it("si el parámetro viene repetido usa el primero", () => {
    expect(parseAdminFilters({ tab: ["registro", "eventos"] }).tab).toBe("registro");
  });

  it("la búsqueda se acota y sin caracteres de control", () => {
    expect(normalizeQuery("a\u0000b\nc")).toBe("a b c");
    expect(normalizeQuery("x".repeat(200))).toHaveLength(80);
  });
});

describe("itemsQuery", () => {
  const q = (s: string) => Object.fromEntries(new URLSearchParams(s));

  it("lugares, todos: sin estado y sin eliminados", () => {
    expect(q(itemsQuery(DEFAULT_FILTERS)!)).toEqual({ kind: "place", deleted: "false", limit: "20", offset: "0" });
  });

  it("estado, búsqueda y página", () => {
    expect(q(itemsQuery({ tab: "eventos", status: "publicados", q: "trova", page: 2 })!)).toEqual({
      kind: "event",
      status: "published",
      q: "trova",
      deleted: "false",
      limit: "20",
      offset: "20",
    });
    expect(q(itemsQuery({ ...DEFAULT_FILTERS, status: "borradores" })!).status).toBe("draft");
    expect(q(itemsQuery({ ...DEFAULT_FILTERS, status: "ocultos" })!).status).toBe("suspended");
  });

  it("eliminados: deleted=true y sin estado", () => {
    const r = q(itemsQuery({ ...DEFAULT_FILTERS, status: "eliminados" })!);
    expect(r.deleted).toBe("true");
    expect(r.status).toBeUndefined();
  });

  it("el registro no pide items", () => {
    expect(itemsQuery({ ...DEFAULT_FILTERS, tab: "registro" })).toBeNull();
  });

  it("escapa la búsqueda", () => {
    expect(itemsQuery({ ...DEFAULT_FILTERS, q: "café & pan" })).toContain("q=caf%C3%A9+%26+pan");
  });
});

describe("adminHref", () => {
  const f = { tab: "eventos", status: "ocultos", q: "feria", page: 3 } as const;

  it("sin cambios conserva todo", () => {
    expect(adminHref(f)).toBe("/admin?tab=eventos&estado=ocultos&q=feria&pagina=3");
  });

  it("los valores por defecto no van en la URL", () => {
    expect(adminHref(DEFAULT_FILTERS)).toBe("/admin");
  });

  it("cambiar estado o búsqueda vuelve a la página 1", () => {
    expect(adminHref(f, { status: "todos" })).toBe("/admin?tab=eventos&q=feria");
    expect(adminHref(f, { q: "" })).toBe("/admin?tab=eventos&estado=ocultos");
  });

  it("cambiar de pestaña quita el estado y la página", () => {
    expect(adminHref(f, { tab: "lugares" })).toBe("/admin?q=feria");
    expect(adminHref(f, { tab: "registro" })).toBe("/admin?tab=registro");
  });

  it("paginar", () => {
    expect(adminHref(f, { page: 4 })).toBe("/admin?tab=eventos&estado=ocultos&q=feria&pagina=4");
    expect(adminHref(f, { page: 1 })).toBe("/admin?tab=eventos&estado=ocultos&q=feria");
  });
});

describe("orden y páginas", () => {
  it("lo más reciente primero", () => {
    const items = [
      { id: "a", updatedAt: "2026-12-01T10:00:00Z" },
      { id: "b", updatedAt: "2026-12-27T10:00:00Z" },
      { id: "c", updatedAt: "2026-12-15T10:00:00-05:00" },
    ];
    expect(sortRecent(items).map((x) => x.id)).toEqual(["b", "c", "a"]);
    expect(items[0].id).toBe("a"); // no cambia la lista original
  });

  it("el registro se ordena por createdAt", () => {
    const actions = [
      { id: "1", createdAt: "2026-12-01T10:00:00Z" },
      { id: "2", createdAt: "2026-12-02T10:00:00Z" },
    ];
    expect(sortRecent(actions).map((x) => x.id)).toEqual(["2", "1"]);
  });

  it("totalPages", () => {
    expect(totalPages(0)).toBe(1);
    expect(totalPages(20)).toBe(1);
    expect(totalPages(21)).toBe(2);
  });
});

describe("estado y acciones de cada fila", () => {
  const place = { kind: "place" as const, status: "published" as const, deleted: false };

  it("etiquetas", () => {
    expect(statusBadge(place).label).toBe("Publicado");
    expect(statusBadge({ status: "draft", deleted: false }).label).toBe("Borrador");
    expect(statusBadge({ status: "suspended", deleted: false }).label).toBe("Oculto");
    expect(statusBadge({ status: "published", deleted: true }).label).toBe("Eliminado");
  });

  it("publicado: ver, ocultar y eliminar", () => {
    expect(rowActions(place)).toEqual({ hide: true, unhide: false, remove: true, menu: false, view: true });
  });

  it("oculto: reactivar, no ocultar ni ver", () => {
    expect(rowActions({ ...place, status: "suspended" })).toMatchObject({ hide: false, unhide: true, view: false });
  });

  it("eliminado: ninguna acción", () => {
    expect(rowActions({ ...place, deleted: true, supportsMenu: true })).toEqual({
      hide: false,
      unhide: false,
      remove: false,
      menu: false,
      view: false,
    });
  });

  it("menú digital solo si el tipo lo admite (supportsMenu) y es un lugar", () => {
    expect(rowActions({ ...place, supportsMenu: true }).menu).toBe(true);
    expect(rowActions({ ...place, supportsMenu: false }).menu).toBe(false);
    expect(rowActions({ ...place, supportsMenu: undefined }).menu).toBe(false);
    expect(rowActions({ ...place, kind: "event", supportsMenu: true }).menu).toBe(false);
  });

  it("eliminar avisa que apaga el menú solo si está activo", () => {
    expect(deleteStopsMenu({ kind: "place", supportsMenu: true, menuEnabled: true })).toBe(true);
    expect(deleteStopsMenu({ kind: "place", supportsMenu: true, menuEnabled: false })).toBe(false);
    expect(deleteStopsMenu({ kind: "place", supportsMenu: false })).toBe(false);
    expect(deleteStopsMenu({ kind: "place" })).toBe(false);
    expect(deleteStopsMenu({ kind: "event", supportsMenu: true, menuEnabled: true })).toBe(false);
  });
});

describe("diálogos", () => {
  it("el motivo es obligatorio y acotado", () => {
    expect(reasonError("")).not.toBeNull();
    expect(reasonError("   ")).not.toBeNull();
    expect(reasonError("Fotos de otro lugar")).toBeNull();
    expect(reasonError("x".repeat(301))).not.toBeNull();
  });

  it("eliminar exige escribir el nombre exacto", () => {
    expect(nameConfirmed("Fonda La Palma", "Fonda La Palma")).toBe(true);
    expect(nameConfirmed("  Fonda La Palma ", "Fonda La Palma")).toBe(true);
    expect(nameConfirmed("fonda la palma", "Fonda La Palma")).toBe(false);
    expect(nameConfirmed("Fonda", "Fonda La Palma")).toBe(false);
    expect(nameConfirmed("", "")).toBe(false);
  });

  it("rutas de la API", () => {
    expect(actionPath("place", "abc", "hide")).toBe("/admin/places/abc/hide");
    expect(actionPath("event", "abc", "delete")).toBe("/admin/events/abc/delete");
    expect(actionPath("place", "a/b", "menu")).toBe("/admin/places/a%2Fb/menu");
  });

  it("errores de la API en español", () => {
    expect(adminErrorMessage(422, "REASON_REQUIRED")).toMatch(/motivo/);
    expect(adminErrorMessage(403, "FORBIDDEN")).toBe("Esta sección es solo para administradores.");
    expect(adminErrorMessage(404, "")).toMatch(/ya no existe/);
    expect(adminErrorMessage(500, "")).toMatch(/nuestro lado/);
  });
});

describe("registro", () => {
  it("texto de cada acción", () => {
    expect(actionLabel("hide")).toBe("Ocultó");
    expect(actionLabel("menu_on")).toBe("Activó el menú digital de");
    expect(actionTarget({ kind: "place", targetName: "Fonda La Palma", targetId: "x" })).toBe(
      "el lugar «Fonda La Palma»",
    );
    expect(actionTarget({ kind: "event", targetId: "0f8fad5b-d9cb-469f" })).toBe("el evento 0f8fad5b…");
  });

  it("fecha en hora de Colombia", () => {
    const s = formatAdminDate("2026-12-27T20:05:00Z").replace(/\s/g, " ");
    expect(s).toContain("27");
    expect(s).toContain("2026");
    expect(s).toContain("3:05");
    expect(formatAdminDate("no-es-fecha")).toBe("");
    expect(formatAdminDate(null)).toBe("");
  });
});

describe("actionSentence", () => {
  it("frases del registro", () => {
    expect(actionSentence({ action: "hide", kind: "event", targetName: "Feria", targetId: "x" })).toBe("Ocultó el evento «Feria»");
    expect(actionSentence({ action: "menu_off", kind: "place", targetName: "Fonda", targetId: "x" })).toBe(
      "Desactivó el menú digital del lugar «Fonda»",
    );
  });
});
