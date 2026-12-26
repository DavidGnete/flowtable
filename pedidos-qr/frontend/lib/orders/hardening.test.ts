// Límite de "Ya pagué" en el seguimiento (contracts.md §6.4 punto 2).

import { describe, expect, it } from "vitest";

import { describeClaimProblem, parseApiError } from "./errors";
import { MAX_CLAIMS, normalizeTracking } from "./normalize";
import { AT_COUNTER_TEXT, paymentPanel } from "./payment";
import type { Tracking } from "./types";

type PayFields = Pick<
  Tracking,
  "status" | "paymentMethod" | "paid" | "paymentClaimed" | "paymentRejection" | "proofsLeft" | "claimsLeft"
>;

const base: PayFields = {
  status: "awaiting_payment",
  paymentMethod: "transfer",
  paid: false,
  paymentClaimed: false,
  paymentRejection: null,
  proofsLeft: 3,
  claimsLeft: 3,
};

describe("seguimiento: claimsLeft", () => {
  it("si no llega, vale 3", () => {
    expect(MAX_CLAIMS).toBe(3);
    expect(normalizeTracking({ status: "awaiting_payment" }).claimsLeft).toBe(3);
    expect(normalizeTracking({ status: "awaiting_payment", claimsLeft: null }).claimsLeft).toBe(3);
    expect(normalizeTracking({ status: "awaiting_payment", claimsLeft: "2" }).claimsLeft).toBe(3);
  });

  it("respeta lo que manda la API, entre 0 y 3", () => {
    expect(normalizeTracking({ status: "awaiting_payment", claimsLeft: 0 }).claimsLeft).toBe(0);
    expect(normalizeTracking({ status: "awaiting_payment", claimsLeft: 2 }).claimsLeft).toBe(2);
    expect(normalizeTracking({ status: "awaiting_payment", claimsLeft: -1 }).claimsLeft).toBe(0);
    expect(normalizeTracking({ status: "awaiting_payment", claimsLeft: 9 }).claimsLeft).toBe(3);
  });
});

describe("seguimiento: sin \"Ya pagué\" disponibles", () => {
  it("transferencia rechazada con claimsLeft = 0: va a la caja", () => {
    const p = paymentPanel({
      ...base,
      claimsLeft: 0,
      paymentRejection: { reason: "No vemos el dinero", at: "x" },
    });
    expect(p).toEqual({
      kind: "transfer",
      later: false,
      rejection: { reason: "No vemos el dinero" },
      atCounter: true,
    });
  });

  it("verificando con claimsLeft = 0: sin \"Subir otra captura\" aunque queden capturas", () => {
    expect(paymentPanel({ ...base, paymentClaimed: true, claimsLeft: 0, proofsLeft: 2 })).toEqual({
      kind: "verifying",
      later: false,
      canUploadMore: false,
      atCounter: true,
    });
  });

  it("vencido con claimsLeft = 0: va a la caja", () => {
    expect(paymentPanel({ ...base, status: "expired", claimsLeft: 0 })).toEqual({
      kind: "late-claim",
      atCounter: true,
    });
  });

  it("con avisos disponibles todo sigue igual", () => {
    expect(paymentPanel({ ...base, claimsLeft: 1 })).toMatchObject({ kind: "transfer", atCounter: false });
    expect(paymentPanel({ ...base, paymentClaimed: true, claimsLeft: 1, proofsLeft: 1 })).toMatchObject({
      canUploadMore: true,
      atCounter: false,
    });
  });

  it("pagado, en caja o cancelado: no aplica", () => {
    expect(paymentPanel({ ...base, claimsLeft: 0, paid: true, status: "received" })).toEqual({ kind: "none" });
    expect(paymentPanel({ ...base, claimsLeft: 0, paymentMethod: "counter", status: "ready" })).toEqual({
      kind: "counter-later",
    });
    expect(paymentPanel({ ...base, claimsLeft: 0, status: "cancelled" })).toEqual({ kind: "none" });
  });

  it("el texto del contrato", () => {
    expect(AT_COUNTER_TEXT).toBe("Acércate a la caja para resolver tu pago");
  });
});

describe("error CLAIM_LIMIT", () => {
  it("se traduce y recarga el seguimiento", () => {
    const r = describeClaimProblem({
      kind: "error",
      status: 409,
      error: parseApiError({ error: { code: "CLAIM_LIMIT", message: "x" } }, 409),
    });
    expect(r.message).toBe("Ya avisaste tu pago varias veces. Acércate a la caja.");
    expect(r.refresh).toBe(true);
  });
});
