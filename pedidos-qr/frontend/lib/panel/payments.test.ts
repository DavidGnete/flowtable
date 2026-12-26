import { describe, expect, it } from "vitest";

import {
  cancelOption,
  claimMarks,
  deliveredOutsideColumns,
  deliveredUnpaid,
  duplicateWarning,
  groupByColumn,
  isDiscardable,
  newClaimIds,
  normalizeBoard,
  paymentBadges,
  primaryAction,
  secondaryActions,
} from "./board";
import { ApiError, parseApiError } from "./errors";
import {
  accountTypesFor,
  displayAccountNumber,
  draftFromMethod,
  emptyMethodDraft,
  methodTitle,
  normalizeAccountNumber,
  recentChangeLabel,
  replaceAt,
  toInputs,
  validateMethod,
  validationFieldError,
  withProvider,
  type MethodDraft,
} from "./payment-methods";
import type { Board, BoardOrder, PaymentMethod } from "./types";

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
    paymentClaimed: false,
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

const proof = (id: string, duplicateOfNumber: number | null = null) => ({
  id,
  status: "pending" as const,
  createdAt: "2026-12-24T12:05:00Z",
  duplicateOfNumber,
  duplicateKind: duplicateOfNumber === null ? null : ("similar" as const),
});

describe("caja: botón principal con transferencia", () => {
  it("transferencia por cobrar: Pago recibido con el total", () => {
    expect(primaryAction(order(), true)).toEqual({ kind: "confirm-payment", label: "Pago recibido · $45.000" });
  });

  it("en caja por cobrar: Confirmar pago", () => {
    expect(primaryAction(order({ paymentMethod: "counter" }), true)).toEqual({
      kind: "confirm-payment",
      label: "Confirmar pago · $45.000",
    });
  });

  it("vencido con Ya pagué: se puede confirmar como pago tardío", () => {
    expect(primaryAction(order({ status: "expired", paymentClaimed: true }), true)).toMatchObject({
      kind: "confirm-payment",
    });
  });

  it("entregado sin pagar: Pago recibido; entregado pagado: nada", () => {
    expect(primaryAction(order({ status: "delivered" }), true)).toEqual({
      kind: "confirm-payment",
      label: "Pago recibido · $45.000",
    });
    expect(primaryAction(order({ status: "delivered", paid: true }), true)).toBeNull();
  });

  it("en preparación sin pagar: el botón grande sigue avanzando", () => {
    expect(primaryAction(order({ status: "received" }), true)).toMatchObject({ to: "preparing" });
  });

  it("en línea sin pagar: nada (lo confirma la pasarela)", () => {
    expect(primaryAction(order({ paymentMethod: "online" }), true)).toBeNull();
    expect(primaryAction(order({ paymentMethod: "online", status: "delivered" }), true)).toBeNull();
  });
});

describe("caja: botones de pago secundarios", () => {
  const kinds = (o: BoardOrder, prep = false) => secondaryActions(o, prep).map((a) => a.kind);

  it("No llegó solo con Ya pagué", () => {
    expect(kinds(order())).toEqual([]);
    expect(kinds(order({ paymentClaimed: true }))).toEqual(["reject-payment"]);
    expect(kinds(order({ paymentClaimed: true, status: "expired" }))).toEqual(["reject-payment"]);
  });

  it("Preparar sin pago solo si el local lo permite y está por cobrar", () => {
    expect(kinds(order(), true)).toEqual(["accept-unpaid"]);
    expect(kinds(order({ paymentMethod: "counter" }), true)).toEqual(["accept-unpaid"]);
    expect(kinds(order({ status: "expired" }), true)).toEqual([]);
    expect(kinds(order({ paymentMethod: "online" }), true)).toEqual([]);
  });

  it("en curso sin pagar: Pago recibido como botón secundario", () => {
    const actions = secondaryActions(order({ status: "preparing" }), true);
    expect(actions).toEqual([{ kind: "confirm-payment", label: "Pago recibido · $45.000" }]);
    expect(kinds(order({ status: "preparing", paymentClaimed: true }))).toEqual([
      "reject-payment",
      "confirm-payment",
    ]);
  });

  it("pagado o cancelado: nada", () => {
    expect(kinds(order({ paid: true, paymentClaimed: true }), true)).toEqual([]);
    expect(kinds(order({ status: "cancelled", paymentClaimed: true }), true)).toEqual([]);
  });
});

describe("caja: menú secundario", () => {
  it("entregado sin pagar: No pagó, con motivo", () => {
    expect(cancelOption(order({ status: "delivered" }))).toEqual({
      label: "No pagó",
      needsReason: true,
      defaultReason: "No pagó",
    });
  });

  it("entregado pagado y vencido: sin menú", () => {
    expect(cancelOption(order({ status: "delivered", paid: true }))).toBeNull();
    expect(cancelOption(order({ status: "expired" }))).toBeNull();
  });

  it("por cobrar sin motivo; en curso con motivo", () => {
    expect(cancelOption(order())).toMatchObject({ label: "Cancelar pedido", needsReason: false });
    expect(cancelOption(order({ status: "received" }))).toMatchObject({ needsReason: true });
  });
});

describe("caja: grupos", () => {
  const orders = [
    order({ id: "a" }),
    order({ id: "b", status: "expired", paymentClaimed: true }),
    order({ id: "c", status: "delivered" }),
    order({ id: "d", status: "delivered", paid: true }),
    order({ id: "e", status: "received" }),
  ];

  it("Por cobrar incluye vencidos con Ya pagué", () => {
    expect(groupByColumn(orders, true)[0].orders.map((o) => o.id)).toEqual(["a", "b"]);
    expect(groupByColumn(orders, false)[0].orders.map((o) => o.id)).toEqual(["a", "b"]);
  });

  it("entregados sin pagar van aparte, no en Entregados", () => {
    expect(deliveredUnpaid(orders).map((o) => o.id)).toEqual(["c"]);
    expect(deliveredOutsideColumns(orders, true).map((o) => o.id)).toEqual(["d"]);
    expect(groupByColumn(orders, false)[2].orders.map((o) => o.id)).toEqual(["d"]);
  });

  it("recibido sin pagar queda en Nuevos", () => {
    expect(groupByColumn(orders, true)[1].orders.map((o) => o.id)).toEqual(["e"]);
  });

  it("descartar: en caja, o transferencia sin Ya pagué", () => {
    expect(isDiscardable(order())).toBe(true);
    expect(isDiscardable(order({ paymentMethod: "counter" }))).toBe(true);
    expect(isDiscardable(order({ paymentClaimed: true }))).toBe(false);
    expect(isDiscardable(order({ status: "received" }))).toBe(false);
    expect(isDiscardable(order({ paymentMethod: "online" }))).toBe(false);
  });
});

describe("caja: insignias de pago", () => {
  const labels = (o: BoardOrder) => paymentBadges(o).map((b) => b.label);

  it("dice el medio y el estado del pago", () => {
    expect(labels(order({ paymentMethod: "counter" }))).toEqual(["Efectivo", "Por cobrar"]);
    expect(labels(order({ paymentClaimed: true }))).toEqual(["Transferencia", "Ya pagó · por verificar"]);
    expect(labels(order({ status: "preparing" }))).toEqual(["Transferencia", "Sin pagar"]);
    expect(labels(order({ status: "preparing", paid: true }))).toEqual(["Transferencia", "Pagado"]);
  });
});

describe("caja: aviso de Ya pagué", () => {
  it("avisa al reclamar y al subir otra captura, no al recargar igual", () => {
    const before = [order({ id: "a" }), order({ id: "b", paymentClaimed: true, proofs: [proof("p1")] })];
    const known = claimMarks(before);
    expect(newClaimIds(known, before)).toEqual([]);

    const after = [
      order({ id: "a", paymentClaimed: true }),
      order({ id: "b", paymentClaimed: true, proofs: [proof("p2"), proof("p1")] }),
    ];
    expect(newClaimIds(known, after)).toEqual(["a", "b"]);
  });

  it("vuelve a avisar si reclama otra vez después de No llegó", () => {
    const claimed = [order({ paymentClaimed: true })];
    const known = claimMarks(claimed);
    const rejected = [order({ paymentClaimed: false })];
    const knownAfterReject = claimMarks(rejected);
    expect(newClaimIds(known, claimed)).toEqual([]);
    expect(newClaimIds(knownAfterReject, claimed)).toEqual(["o1"]);
  });

  it("pagado: no avisa", () => {
    expect(newClaimIds(new Set(), [order({ paid: true, paymentClaimed: true })])).toEqual([]);
  });
});

describe("caja: captura repetida", () => {
  it("avisa con el número del otro pedido", () => {
    expect(duplicateWarning([proof("p1")])).toBeNull();
    expect(duplicateWarning([proof("p2"), proof("p1", 12)])?.text).toBe(
      "Se parece a la del Pedido 12. Revisa el monto y la hora.",
    );
  });
});

describe("caja: respuesta sin campos nuevos", () => {
  it("completa proofs, paymentClaimed y prepareBeforePayment", () => {
    const old = {
      orders: [{ ...order(), proofs: undefined, paymentClaimed: undefined }],
      hasPreparation: true,
      serverTime: "2026-12-24T12:00:00Z",
    } as unknown as Board;
    const b = normalizeBoard(old);
    expect(b.prepareBeforePayment).toBe(false);
    expect(b.orders[0].proofs).toEqual([]);
    expect(b.orders[0].paymentClaimed).toBe(false);
  });
});

describe("medios de pago: tipos por banco", () => {
  it("cada banco tiene sus tipos", () => {
    expect(accountTypesFor.bancolombia).toEqual(["savings", "checking", "key"]);
    expect(accountTypesFor.nequi).toEqual(["phone", "key"]);
    expect(accountTypesFor.nu).toEqual(["savings", "key"]);
  });

  it("al cambiar de banco conserva el tipo si existe", () => {
    const d = emptyMethodDraft("bancolombia");
    expect(withProvider({ ...d, accountType: "key" }, "nequi").accountType).toBe("key");
    expect(withProvider({ ...d, accountType: "checking" }, "nu").accountType).toBe("savings");
    expect(withProvider(d, "nequi").accountType).toBe("phone");
  });
});

describe("medios de pago: normalizar y validar", () => {
  it.each([
    ["savings", "123-456 789 01", "12345678901"],
    ["phone", "+57 300 123 4567", "3001234567"],
    ["phone", "300-123-4567", "3001234567"],
    ["key", " @mi-llave.co ", "@mi-llave.co"],
  ] as const)("%s %s → %s", (type, raw, want) => {
    expect(normalizeAccountNumber(type, raw)).toBe(want);
  });

  const draft = (over: Partial<MethodDraft>): MethodDraft => ({
    ...emptyMethodDraft("bancolombia"),
    accountNumber: "12345678901",
    holderName: "  Ana   Pérez ",
    ...over,
  });

  it("devuelve el cuerpo normalizado", () => {
    const v = validateMethod(draft({ accountNumber: "123 456 789 01", note: " Escribe tu pedido " }));
    expect(v).toEqual({
      ok: true,
      input: {
        provider: "bancolombia",
        accountType: "savings",
        accountNumber: "12345678901",
        holderName: "Ana Pérez",
        qrImageKey: null,
        note: "Escribe tu pedido",
        isActive: true,
      },
    });
  });

  it("conserva el id al editar", () => {
    const v = validateMethod(draft({ id: "m1" }));
    expect(v.ok && v.input.id).toBe("m1");
  });

  it.each([
    ["savings", "12345"],
    ["savings", "12345a789"],
    ["checking", "1".repeat(21)],
    ["phone", "2001234567"],
    ["phone", "300123456"],
    ["key", "ab"],
    ["key", "mi llave!"],
  ] as const)("rechaza %s %s", (accountType, accountNumber) => {
    const provider = accountType === "phone" ? "nequi" : "bancolombia";
    const v = validateMethod(draft({ provider, accountType, accountNumber }));
    expect(v.ok).toBe(false);
    if (!v.ok) expect(Object.keys(v.errors)).toEqual(["accountNumber"]);
  });

  it("rechaza tipo que el banco no tiene, titular vacío y nota larga", () => {
    const v = validateMethod(draft({ provider: "nequi", accountType: "savings", holderName: " ", note: "x".repeat(141) }));
    expect(v.ok).toBe(false);
    if (!v.ok) expect(Object.keys(v.errors).sort()).toEqual(["accountType", "holderName", "note"]);
  });
});

describe("medios de pago: lista y errores", () => {
  const m: PaymentMethod = {
    id: "m1",
    provider: "nequi",
    accountType: "phone",
    accountNumber: "3001234567",
    holderName: "Ana",
    qrImageKey: null,
    note: "",
    isActive: true,
  };

  it("reenvía los guardados con su id y reemplaza o agrega", () => {
    const list = toInputs([m]);
    expect(list[0].id).toBe("m1");
    expect(replaceAt(list, 0, { ...list[0], isActive: false })[0].isActive).toBe(false);
    expect(replaceAt(list, null, { ...list[0], id: undefined })).toHaveLength(2);
    expect(draftFromMethod(m)).toMatchObject({ id: "m1", provider: "nequi" });
  });

  it("muestra el número y el título", () => {
    expect(displayAccountNumber("phone", "3001234567")).toBe("300 123 4567");
    expect(displayAccountNumber("savings", "12345678901")).toBe("12345678901");
    expect(methodTitle(m)).toBe("Nequi · Celular");
  });

  it("VALIDATION_ERROR del servidor va al campo del medio que se edita", () => {
    const err = parseApiError(422, {
      error: { code: "VALIDATION_ERROR", message: "x", details: { index: 1, field: "accountNumber" } },
    });
    expect(validationFieldError(err, 1, "phone")).toEqual({
      field: "accountNumber",
      message: "Escribe un celular de 10 dígitos que empiece por 3.",
    });
    expect(validationFieldError(err, 0, "phone")).toBeNull();
    expect(validationFieldError(new ApiError(422, "NO_PAYMENT_METHODS", "x"), 1, "phone")).toBeNull();
  });

  it("traduce los errores de pago", () => {
    const msg = (code: string) => parseApiError(422, { error: { code, message: "" } }).message;
    expect(msg("NO_PAYMENT_METHODS")).toMatch(/al menos una cuenta activa/);
    expect(msg("NO_PAYMENT_OPTION")).toMatch(/al menos una forma de pago/);
    expect(msg("INVALID_IMAGE_KEY")).toMatch(/Súbelo de nuevo/);
    expect(msg("NOTHING_TO_REJECT")).toMatch(/Ya actualizamos el tablero/);
    expect(msg("PREPAY_REQUIRED")).toMatch(/Ajustes/);
  });
});

describe("medios de pago: aviso de cambio reciente", () => {
  const now = Date.parse("2026-12-24T12:00:00Z");
  it.each([
    [null, null],
    ["2026-12-24T11:55:00Z", "Cambiaste tus datos de pago hace 5 min"],
    ["2026-12-24T11:59:40Z", "Cambiaste tus datos de pago hace un momento"],
    ["2026-12-24T11:00:00Z", "Cambiaste tus datos de pago hace 1 hora"],
    ["2026-12-24T02:00:00Z", "Cambiaste tus datos de pago hace 10 horas"],
    ["2026-12-23T11:59:00Z", null],
    ["no es fecha", null],
  ])("%s → %s", (updatedAt, want) => {
    expect(recentChangeLabel(updatedAt, now)).toBe(want);
  });
});
