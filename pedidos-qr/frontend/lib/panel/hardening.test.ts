// Endurecimiento de pagos en la caja (contracts.md §6.4, puntos 3, 4 y 5).

import { describe, expect, it } from "vitest";

import {
  DISCARD_CONFIRM_TEXT,
  duplicateText,
  duplicateWarning,
  latestProofId,
  normalizeBoard,
  normalizeBoardOrder,
  normalizeProof,
} from "./board";
import { parseApiError } from "./errors";
import type { Board, BoardOrder, Proof } from "./types";

function proof(over: Partial<Proof> = {}): Proof {
  return {
    id: "p1",
    status: "pending",
    createdAt: "2026-12-24T12:05:00Z",
    duplicateOfNumber: null,
    duplicateKind: null,
    ...over,
  };
}

function order(over: Partial<BoardOrder> = {}): BoardOrder {
  return {
    id: "o1",
    number: 23,
    status: "awaiting_payment",
    servicePointId: "p7",
    pointLabel: "Mesa 7",
    pointKind: "table",
    fulfillment: "serve",
    customerName: "Ana",
    paymentMethod: "transfer",
    paid: false,
    paymentClaimed: true,
    proofs: [],
    latePayment: false,
    verifyAge: false,
    items: [],
    notes: "",
    totalCents: 4_500_000,
    createdAt: "2026-12-24T12:00:00Z",
    expiresAt: "2026-12-24T12:20:00Z",
    ...over,
  };
}

describe("caja: tipo de captura repetida", () => {
  it("normaliza: con número y sin tipo es similar", () => {
    const raw = { ...proof({ duplicateOfNumber: 12 }), duplicateKind: undefined } as unknown as Proof;
    expect(normalizeProof(raw)).toMatchObject({ duplicateOfNumber: 12, duplicateKind: "similar" });
  });

  it("normaliza: sin número no hay aviso, aunque llegue un tipo", () => {
    expect(normalizeProof(proof({ duplicateKind: "exact" })).duplicateKind).toBeNull();
    const raw = { ...proof(), duplicateOfNumber: undefined, duplicateKind: undefined } as unknown as Proof;
    expect(normalizeProof(raw)).toMatchObject({ duplicateOfNumber: null, duplicateKind: null });
  });

  it("normaliza: un tipo desconocido con número cuenta como similar", () => {
    const raw = proof({ duplicateOfNumber: 4, duplicateKind: "weird" as unknown as "exact" });
    expect(normalizeProof(raw).duplicateKind).toBe("similar");
  });

  it("respeta exact y similar", () => {
    expect(normalizeProof(proof({ duplicateOfNumber: 9, duplicateKind: "exact" })).duplicateKind).toBe("exact");
    expect(normalizeProof(proof({ duplicateOfNumber: 9, duplicateKind: "similar" })).duplicateKind).toBe("similar");
  });

  it("textos: fuerte para exact, suave para similar", () => {
    expect(duplicateText("exact", 12)).toBe("Esta captura es igual a la del Pedido 12");
    expect(duplicateText("similar", 12)).toBe("Se parece a la del Pedido 12. Revisa el monto y la hora.");
  });

  it("elige el aviso: exact gana aunque sea más vieja", () => {
    const w = duplicateWarning([
      proof({ id: "p3", duplicateOfNumber: 30, duplicateKind: "similar" }),
      proof({ id: "p2" }),
      proof({ id: "p1", duplicateOfNumber: 12, duplicateKind: "exact" }),
    ]);
    expect(w).toEqual({ kind: "exact", number: 12, text: "Esta captura es igual a la del Pedido 12" });
  });

  it("entre iguales, la más nueva (primera de la lista)", () => {
    const w = duplicateWarning([
      proof({ id: "p2", duplicateOfNumber: 30, duplicateKind: "similar" }),
      proof({ id: "p1", duplicateOfNumber: 12, duplicateKind: "similar" }),
    ]);
    expect(w?.number).toBe(30);
    expect(w?.kind).toBe("similar");
  });

  it("sin repetidas, sin aviso; sin tipo se avisa suave", () => {
    expect(duplicateWarning([proof()])).toBeNull();
    expect(duplicateWarning([])).toBeNull();
    const old = { ...proof({ duplicateOfNumber: 5 }), duplicateKind: undefined } as unknown as Proof;
    expect(duplicateWarning([old])?.kind).toBe("similar");
  });

  it("el tablero y la respuesta de una acción completan duplicateKind", () => {
    const old = { ...proof({ duplicateOfNumber: 7 }), duplicateKind: undefined } as unknown as Proof;
    const b = normalizeBoard({
      orders: [order({ proofs: [old] })],
      hasPreparation: true,
      prepareBeforePayment: false,
      serverTime: "2026-12-24T12:00:00Z",
    } as Board);
    expect(b.orders[0].proofs[0].duplicateKind).toBe("similar");
    expect(normalizeBoardOrder(order({ proofs: [old] })).proofs[0].duplicateKind).toBe("similar");
  });
});

describe("caja: \"No llegó\" con la captura que se ve", () => {
  it("sin capturas: null", () => {
    expect(latestProofId([])).toBeNull();
  });

  it("la más nueva por fecha, aunque no venga primera", () => {
    expect(
      latestProofId([
        proof({ id: "a", createdAt: "2026-12-24T12:05:00Z" }),
        proof({ id: "b", createdAt: "2026-12-24T12:09:00Z" }),
        proof({ id: "c", createdAt: "2026-12-24T12:07:00Z" }),
      ]),
    ).toBe("b");
  });

  it("empate o fecha ilegible: la primera (la API manda la más nueva primero)", () => {
    expect(latestProofId([proof({ id: "a" }), proof({ id: "b" })])).toBe("a");
    expect(latestProofId([proof({ id: "a", createdAt: "" }), proof({ id: "b", createdAt: "x" })])).toBe("a");
    expect(latestProofId([proof({ id: "a", createdAt: "" }), proof({ id: "b" })])).toBe("b");
  });

  it("NEW_PROOF se traduce al texto del contrato", () => {
    const e = parseApiError(409, { error: { code: "NEW_PROOF", message: "x" } });
    expect(e.code).toBe("NEW_PROOF");
    expect(e.message).toBe("Llegó una captura nueva. Revísala antes de responder.");
  });
});

describe("caja: descartar pendientes", () => {
  it("avisa que también caen los \"Ya pagué\" de más de 30 minutos", () => {
    expect(DISCARD_CONFIRM_TEXT).toContain("Se cancelan los pedidos sin pagar de este punto");
    expect(DISCARD_CONFIRM_TEXT).toContain("hace más de 30 minutos");
  });
});
