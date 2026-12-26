import { describe, expect, it } from "vitest";

import { copyWith } from "./clipboard";
import { buildOrderRequest } from "./checkout";
import { describeClaimProblem, parseApiError } from "./errors";
import { normalizeTracking } from "./normalize";
import {
  accountTypeText,
  amountToCopy,
  checkoutMethods,
  checkoutPayHint,
  displayAccountNumber,
  isLive,
  MAX_PROOF_BYTES,
  paymentPanel,
  proofFileProblem,
  providerName,
  resolveCheckoutMethod,
  showsCountdown,
  submitLabel,
} from "./payment";
import { nextStepText, orderProgress } from "./progress";
import { looksEnded, statusText } from "./status";
import type { Tracking } from "./types";

type PayFields = Pick<
  Tracking,
  "status" | "paymentMethod" | "paid" | "paymentClaimed" | "paymentRejection" | "proofsLeft" | "claimsLeft"
>;

const point = { label: "Mesa 7", kind: "table", fulfillment: "serve" as const, showLabel: true };

const unpaidTransfer: PayFields = {
  status: "awaiting_payment",
  paymentMethod: "transfer",
  paid: false,
  paymentClaimed: false,
  paymentRejection: null,
  proofsLeft: 3,
  claimsLeft: 3,
};

describe("checkout: medio de pago", () => {
  it("ofrece solo lo que acepta el local, caja primero", () => {
    expect(checkoutMethods({ acceptsCounter: true, acceptsTransfer: true })).toEqual(["counter", "transfer"]);
    expect(checkoutMethods({ acceptsCounter: true })).toEqual(["counter"]);
    expect(checkoutMethods({ acceptsCounter: false, acceptsTransfer: true })).toEqual(["transfer"]);
    expect(checkoutMethods({ acceptsCounter: false, acceptsTransfer: false })).toEqual([]);
  });

  it("con una sola opción ya viene elegida; respeta la elección si sigue disponible", () => {
    expect(resolveCheckoutMethod(["transfer"], null)).toBe("transfer");
    expect(resolveCheckoutMethod(["counter", "transfer"], null)).toBe("counter");
    expect(resolveCheckoutMethod(["counter", "transfer"], "transfer")).toBe("transfer");
    // El local apagó la transferencia mientras elegía.
    expect(resolveCheckoutMethod(["counter"], "transfer")).toBe("counter");
    expect(resolveCheckoutMethod([], "counter")).toBeNull();
  });

  it("el botón dice cómo se paga", () => {
    expect(submitLabel("counter", "$45.000")).toBe("Pedir y pagar en caja · $45.000");
    expect(submitLabel("transfer", "$45.000")).toBe("Pedir y pagar por transferencia · $45.000");
    expect(checkoutPayHint("transfer")).toContain("cuenta");
  });

  it("manda el medio elegido en el cuerpo", () => {
    const base = { qrToken: "t", customerName: "Ana", tip: { kind: "none" } as const, tipCents: 0, notes: "", lines: [] };
    expect(buildOrderRequest({ ...base, paymentMethod: "transfer" }).paymentMethod).toBe("transfer");
    expect(buildOrderRequest(base).paymentMethod).toBe("counter");
  });
});

describe("seguimiento: bloque de pago", () => {
  it("transferencia sin pagar: datos y \"Ya pagué\"", () => {
    expect(paymentPanel(unpaidTransfer)).toEqual({ kind: "transfer", later: false, rejection: null, atCounter: false });
    expect(showsCountdown(unpaidTransfer)).toBe(true);
  });

  it("con \"Ya pagué\": verificando, sin cuenta regresiva, y otra captura si quedan", () => {
    const claimed = { ...unpaidTransfer, paymentClaimed: true, proofsLeft: 1 };
    expect(paymentPanel(claimed)).toEqual({ kind: "verifying", later: false, canUploadMore: true, atCounter: false });
    expect(paymentPanel({ ...claimed, proofsLeft: 0 })).toEqual({
      kind: "verifying",
      later: false,
      canUploadMore: false,
      atCounter: false,
    });
    expect(showsCountdown(claimed)).toBe(false);
  });

  it("rechazado: muestra el motivo y vuelve a pedir \"Ya pagué\"", () => {
    const rejected = { ...unpaidTransfer, paymentRejection: { reason: "No vemos el dinero", at: "x" } };
    expect(paymentPanel(rejected)).toEqual({
      kind: "transfer",
      later: false,
      rejection: { reason: "No vemos el dinero" },
      atCounter: false,
    });
    // El motivo va en el aviso del bloque de pago; el título no cambia.
    expect(statusText({ ...rejected, number: 3, point })).toBe("Paga por transferencia");
  });

  it("pagado o cancelado: nada de pago; progreso normal", () => {
    expect(paymentPanel({ ...unpaidTransfer, status: "received", paid: true })).toEqual({ kind: "none" });
    expect(paymentPanel({ ...unpaidTransfer, status: "cancelled" })).toEqual({ kind: "none" });
  });

  it("preparando sin pagar: \"Pendiente de pago\" con transferencia o en caja", () => {
    expect(paymentPanel({ ...unpaidTransfer, status: "preparing" })).toEqual({
      kind: "transfer",
      later: true,
      rejection: null,
      atCounter: false,
    });
    expect(paymentPanel({ ...unpaidTransfer, status: "delivered", paymentClaimed: true })).toEqual({
      kind: "verifying",
      later: true,
      canUploadMore: true,
      atCounter: false,
    });
    expect(paymentPanel({ ...unpaidTransfer, paymentMethod: "counter", status: "ready" })).toEqual({
      kind: "counter-later",
    });
    // En caja esperando pago: lo dice el estado, no hace falta otro bloque.
    expect(paymentPanel({ ...unpaidTransfer, paymentMethod: "counter" })).toEqual({ kind: "none" });
  });

  it("vencido: puede avisar que ya transfirió; con aviso se ve verificando, no vencido", () => {
    const expired = { ...unpaidTransfer, status: "expired" as const };
    expect(paymentPanel(expired)).toEqual({ kind: "late-claim", atCounter: false });
    expect(looksEnded({ ...expired, number: 3, point })).toBe(true);

    const claimed = { ...expired, paymentClaimed: true };
    expect(paymentPanel(claimed).kind).toBe("verifying");
    expect(looksEnded({ ...claimed, number: 3, point })).toBe(false);
    expect(statusText({ ...claimed, number: 3, point })).toBe("Estamos verificando tu pago");
    expect(orderProgress({ ...claimed, number: 3, point, store: { hasPreparation: false } })?.current).toBe(0);
  });
});


describe("seguimiento: textos con transferencia", () => {
  it("estado y qué sigue", () => {
    const t = { ...unpaidTransfer, number: 23, point, store: { hasPreparation: true } };
    expect(statusText(t)).toBe("Paga por transferencia");
    expect(nextStepText(t)).toContain("transferencia");
    expect(nextStepText({ ...t, paymentClaimed: true })).toContain("revisando");
    expect(orderProgress(t)?.steps[0].label).toBe("Pagar");
    // En caja sigue igual (contracts.md §4).
    expect(statusText({ ...t, paymentMethod: "counter" })).toBe("Paga en la caja. Muestra este número: 23");
  });
});

describe("seguimiento en vivo (url del stream)", () => {
  it("solo se apaga con cancelado, entregado pagado o vencido sin \"Ya pagué\"", () => {
    expect(isLive({ status: "cancelled", paid: false, paymentClaimed: true })).toBe(false);
    expect(isLive({ status: "delivered", paid: true, paymentClaimed: false })).toBe(false);
    expect(isLive({ status: "delivered", paid: false, paymentClaimed: false })).toBe(true);
    expect(isLive({ status: "expired", paid: false, paymentClaimed: false })).toBe(false);
    expect(isLive({ status: "expired", paid: false, paymentClaimed: true })).toBe(true);
    expect(isLive({ status: "awaiting_payment", paid: false, paymentClaimed: false })).toBe(true);
    expect(isLive({ status: "ready", paid: true, paymentClaimed: false })).toBe(true);
  });
});

describe("cuentas del local", () => {
  it("nombres y tipos en palabras simples", () => {
    expect(providerName("bancolombia")).toBe("Bancolombia");
    expect(providerName("nu")).toBe("Nu");
    expect(accountTypeText("savings")).toBe("Cuenta de ahorros");
    expect(accountTypeText("phone")).toBe("Número de celular");
    expect(accountTypeText("key")).toBe("Llave Bre-B");
    expect(accountTypeText("otro")).toBe("Cuenta");
  });

  it("copia el valor en pesos sin signos y separa el celular al mostrarlo", () => {
    expect(amountToCopy(4_500_000)).toBe("45000");
    expect(displayAccountNumber("phone", "3001234567")).toBe("300 123 4567");
    expect(displayAccountNumber("savings", "12345678901")).toBe("12345678901");
    expect(displayAccountNumber("key", "@tienda.ana")).toBe("@tienda.ana");
  });
});

describe("captura del pago", () => {
  it("acepta imágenes hasta 5 MB", () => {
    expect(proofFileProblem({ type: "image/png", size: 200_000 })).toBeNull();
    expect(proofFileProblem({ type: "image/jpeg", size: MAX_PROOF_BYTES })).toBeNull();
    expect(proofFileProblem({ type: "image/jpeg", size: MAX_PROOF_BYTES + 1 })).toContain("5 MB");
    expect(proofFileProblem({ type: "application/pdf", size: 100 })).toContain("imagen");
    expect(proofFileProblem({ type: "", size: 100 })).toContain("imagen");
  });
});

describe("errores de \"Ya pagué\"", () => {
  const err = (code: string, status: number) =>
    describeClaimProblem({ kind: "error", status, error: parseApiError({ error: { code, message: "x" } }, status) });

  it("traduce cada código nuevo sin jerga", () => {
    const codes: [string, number][] = [
      ["NOT_TRANSFER", 409],
      ["ALREADY_PAID", 409],
      ["ORDER_CLOSED", 409],
      ["PROOF_LIMIT", 409],
      ["INVALID_IMAGE", 422],
      ["IMAGE_TOO_LARGE", 413],
      ["IMAGE_TOO_MANY_PIXELS", 422],
      ["BUSY", 503],
      ["RATE_LIMITED", 429],
      ["CLAIM_LIMIT", 409],
    ];
    const seen = new Set<string>();
    for (const [code, status] of codes) {
      const m = err(code, status).message;
      expect(m).not.toMatch(/[A-Z]{2,}_[A-Z]/);
      seen.add(m);
    }
    expect(seen.size).toBe(codes.length);
    expect(err("PROOF_LIMIT", 409).message).toContain("3 capturas");
    expect(err("ALREADY_PAID", 409).refresh).toBe(true);
    expect(err("BUSY", 503).refresh).toBe(false);
  });

  it("sin código usa el estado HTTP; sin conexión lo dice", () => {
    expect(describeClaimProblem({ kind: "error", status: 413, error: parseApiError(null, 413) }).message).toContain(
      "5 MB",
    );
    expect(describeClaimProblem({ kind: "error", status: 429, error: parseApiError(null, 429) }).message).toContain(
      "Espera un minuto",
    );
    expect(describeClaimProblem({ kind: "network" }).message).toContain("conexión");
  });
});

describe("seguimiento sin los campos de pago (API anterior)", () => {
  it("rellena con valores seguros", () => {
    const t = normalizeTracking({ status: "received", paymentMethod: "counter", number: 1 });
    expect(t.paid).toBe(true);
    expect(t.paymentClaimed).toBe(false);
    expect(t.paymentRejection).toBeNull();
    expect(t.proofsLeft).toBe(0);
    expect(t.transfer).toBeNull();
    expect(normalizeTracking({ status: "awaiting_payment" }).paid).toBe(false);
  });

  it("respeta lo que manda la API", () => {
    const t = normalizeTracking({
      status: "preparing",
      paid: false,
      paymentClaimed: true,
      paymentRejection: null,
      proofsLeft: 2,
      transfer: {
        reference: "Pedido 23",
        methods: [
          { provider: "nequi", accountType: "phone", accountNumber: "3001234567", holderName: "Ana", qrImageKey: null, note: "" },
        ],
      },
    });
    expect(t.paid).toBe(false);
    expect(t.proofsLeft).toBe(2);
    expect(t.transfer?.methods).toHaveLength(1);
  });
});

describe("copiar", () => {
  it("usa el portapapeles en contexto seguro y si falla, el método antiguo", async () => {
    const copied: string[] = [];
    const ok = await copyWith("45000", {
      secure: true,
      clipboard: { writeText: async (t) => void copied.push(t) },
      legacyCopy: () => false,
    });
    expect(ok).toBe(true);
    expect(copied).toEqual(["45000"]);

    let legacy = "";
    const viaLegacy = await copyWith("Pedido 23", {
      secure: false, // http://192.168… en la red local
      clipboard: undefined,
      legacyCopy: (t) => ((legacy = t), true),
    });
    expect(viaLegacy).toBe(true);
    expect(legacy).toBe("Pedido 23");

    const denied = await copyWith("x", {
      secure: true,
      clipboard: { writeText: async () => Promise.reject(new Error("no")) },
      legacyCopy: () => false,
    });
    expect(denied).toBe(false);
  });
});
