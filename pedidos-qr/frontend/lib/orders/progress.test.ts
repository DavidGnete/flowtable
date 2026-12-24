import { describe, expect, it } from "vitest";

import { nextStepText, orderProgress } from "./progress";

const base = {
  number: 12,
  paymentMethod: "counter" as const,
  point: { label: "Mesa 7", kind: "table", fulfillment: "serve" as const, showLabel: true },
  store: { hasPreparation: true },
};

describe("pasos del seguimiento", () => {
  it("con preparación y pago en caja muestra los cinco pasos", () => {
    const p = orderProgress({ ...base, status: "preparing" });
    expect(p?.steps.map((s) => s.label)).toEqual([
      "Pagar",
      "Recibido",
      "Preparando",
      "Listo",
      "Entregado",
    ]);
    expect(p?.current).toBe(2);
  });

  it("sin preparación salta de recibido a listo", () => {
    const p = orderProgress({ ...base, store: { hasPreparation: false }, status: "ready" });
    expect(p?.steps.map((s) => s.status)).toEqual([
      "awaiting_payment",
      "received",
      "ready",
      "delivered",
    ]);
    expect(p?.current).toBe(2);
  });

  it("con pago en línea no muestra el paso de pagar en caja", () => {
    const p = orderProgress({ ...base, paymentMethod: "online", status: "received" });
    expect(p?.steps[0].status).toBe("received");
    expect(p?.current).toBe(0);
  });

  it("vencido y cancelado no muestran pasos", () => {
    expect(orderProgress({ ...base, status: "expired" })).toBeNull();
    expect(orderProgress({ ...base, status: "cancelled" })).toBeNull();
  });
});

describe("qué sigue", () => {
  it("listo para llevar a la mesa o para recoger", () => {
    expect(nextStepText({ ...base, status: "ready" })).toBe("Quédate en Mesa 7.");
    expect(
      nextStepText({
        ...base,
        status: "ready",
        point: { ...base.point, fulfillment: "pickup", label: "la barra" },
      }),
    ).toBe("Muestra el número 12 al recogerlo.");
  });

  it("recibido depende de si el local prepara", () => {
    expect(nextStepText({ ...base, status: "received" })).toMatch(/prepararlo/);
    expect(nextStepText({ ...base, store: { hasPreparation: false }, status: "received" })).toMatch(
      /listo/,
    );
  });
});
