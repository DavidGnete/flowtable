import { describe, expect, it } from "vitest";

import type { OrderStatus } from "@/lib/orders/types";

import { buttonClasses, cx, noticeRole, orderStatusBadge } from "./variants";

describe("cx", () => {
  it("une clases y descarta las vacías", () => {
    expect(cx("a", false, null, undefined, "", "b")).toBe("a b");
    expect(cx()).toBe("");
  });
});

describe("buttonClasses", () => {
  it("por defecto es primario, 44 px y lee los tokens --ui-*", () => {
    const c = buttonClasses();
    expect(c).toContain("bg-ui-accent");
    expect(c).toContain("text-ui-on-accent");
    expect(c).toContain("min-h-11");
    expect(c).not.toContain("w-full");
  });

  it("aplica variante, tamaño, ancho y clases extra", () => {
    const c = buttonClasses({ variant: "danger", size: "xl", fullWidth: true, className: "mt-4" });
    expect(c).toContain("bg-ui-danger");
    expect(c).toContain("min-h-18");
    expect(c).toContain("w-full");
    expect(c.endsWith("mt-4")).toBe(true);
  });

  it("todas las variantes y tamaños cumplen el mínimo táctil y tienen foco visible", () => {
    for (const variant of ["primary", "secondary", "danger", "ghost"] as const) {
      for (const size of ["md", "lg", "xl"] as const) {
        const c = buttonClasses({ variant, size });
        expect(c).toMatch(/min-h-(11|13|18)/);
        expect(c).toContain("focus-visible:outline-3");
      }
    }
  });
});

describe("orderStatusBadge", () => {
  it("tiene texto para cada estado del pedido", () => {
    const all: OrderStatus[] = [
      "awaiting_payment",
      "received",
      "preparing",
      "ready",
      "delivered",
      "cancelled",
      "expired",
    ];
    for (const s of all) expect(orderStatusBadge[s].label.length).toBeGreaterThan(0);
    expect(orderStatusBadge.awaiting_payment).toEqual({ label: "Por cobrar", tone: "due" });
  });
});

describe("noticeRole", () => {
  it("errores y sin conexión interrumpen; info y éxito no", () => {
    expect(noticeRole("error")).toBe("alert");
    expect(noticeRole("offline")).toBe("alert");
    expect(noticeRole("info")).toBe("status");
    expect(noticeRole("success")).toBe("status");
  });
});
