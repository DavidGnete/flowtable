// Medios de pago del local para recibir transferencias (contracts.md §6.1).
// Espejo de la validación del servidor: aquí solo sirve para avisar antes de
// enviar; quien decide es la API.

import { ApiError } from "./errors";
import type { AccountType, PaymentMethod, PaymentMethodInput, PaymentProvider } from "./types";

export const MAX_PAYMENT_METHODS = 5;
export const MAX_HOLDER = 80;
export const MAX_NOTE = 140;

export const providers: { value: PaymentProvider; label: string }[] = [
  { value: "bancolombia", label: "Bancolombia" },
  { value: "nequi", label: "Nequi" },
  { value: "nu", label: "Nu" },
];

export const providerLabel: Record<PaymentProvider, string> = {
  bancolombia: "Bancolombia",
  nequi: "Nequi",
  nu: "Nu",
};

/** Tipos de cuenta que acepta cada banco, en el orden en que se ofrecen. */
export const accountTypesFor: Record<PaymentProvider, AccountType[]> = {
  bancolombia: ["savings", "checking", "key"],
  nequi: ["phone", "key"],
  nu: ["savings", "key"],
};

export const accountTypeLabel: Record<AccountType, string> = {
  savings: "Ahorros",
  checking: "Corriente",
  phone: "Celular",
  key: "Llave Bre-B",
};

/** Etiqueta del campo del número según el tipo. */
export const accountNumberLabel: Record<AccountType, string> = {
  savings: "Número de cuenta",
  checking: "Número de cuenta",
  phone: "Número de celular",
  key: "Tu llave",
};

export const accountNumberHint: Record<AccountType, string> = {
  savings: "Solo números. Puedes pegarlo con espacios o guiones.",
  checking: "Solo números. Puedes pegarlo con espacios o guiones.",
  phone: "El celular de tu Nequi, de 10 dígitos.",
  key: "La llave Bre-B tal como la tienes en tu app: celular, correo o código.",
};

/** Quita espacios y guiones (y un +57 en celulares). Las llaves solo pierden espacios. */
export function normalizeAccountNumber(type: AccountType, raw: string): string {
  const trimmed = raw.trim();
  if (type === "key") return trimmed.replace(/\s/g, "");
  let v = trimmed.replace(/[\s-]/g, "");
  if (type === "phone") v = v.replace(/^\+57/, "");
  return v;
}

export type MethodField = "provider" | "accountType" | "accountNumber" | "holderName" | "note";
export type MethodErrors = Partial<Record<MethodField, string>>;

/** Mensaje para el dueño cuando un campo no es válido. */
export function fieldMessage(field: MethodField, type: AccountType): string {
  switch (field) {
    case "provider":
      return "Elige el banco o la app.";
    case "accountType":
      return "Elige un tipo de cuenta que tenga ese banco.";
    case "holderName":
      return `Escribe a nombre de quién está la cuenta (hasta ${MAX_HOLDER} letras).`;
    case "note":
      return `La nota puede tener hasta ${MAX_NOTE} letras.`;
    case "accountNumber":
      if (type === "phone") return "Escribe un celular de 10 dígitos que empiece por 3.";
      if (type === "key") return "Escribe tu llave sin espacios: letras, números, @ . _ + o -, de 3 a 60.";
      return "Escribe el número de cuenta: solo números, de 6 a 20 dígitos.";
  }
}

const accountPattern: Record<AccountType, RegExp> = {
  savings: /^\d{6,20}$/,
  checking: /^\d{6,20}$/,
  phone: /^3\d{9}$/,
  key: /^[A-Za-z0-9@._+-]{3,60}$/,
};

/** Lo que se edita en el formulario de un medio. */
export type MethodDraft = {
  id?: string;
  provider: PaymentProvider;
  accountType: AccountType;
  accountNumber: string;
  holderName: string;
  qrImageKey: string | null;
  note: string;
  isActive: boolean;
};

export function emptyMethodDraft(provider: PaymentProvider = "bancolombia"): MethodDraft {
  return {
    provider,
    accountType: accountTypesFor[provider][0],
    accountNumber: "",
    holderName: "",
    qrImageKey: null,
    note: "",
    isActive: true,
  };
}

export function draftFromMethod(m: PaymentMethod): MethodDraft {
  return {
    id: m.id,
    provider: m.provider,
    accountType: m.accountType,
    accountNumber: m.accountNumber,
    holderName: m.holderName,
    qrImageKey: m.qrImageKey,
    note: m.note,
    isActive: m.isActive,
  };
}

/** Al cambiar de banco, conserva el tipo si ese banco lo tiene; si no, el primero. */
export function withProvider(d: MethodDraft, provider: PaymentProvider): MethodDraft {
  const types = accountTypesFor[provider];
  return { ...d, provider, accountType: types.includes(d.accountType) ? d.accountType : types[0] };
}

/** Valida y normaliza. Devuelve el cuerpo para la API o los errores por campo. */
export function validateMethod(
  d: MethodDraft,
): { ok: true; input: PaymentMethodInput } | { ok: false; errors: MethodErrors } {
  const errors: MethodErrors = {};
  if (!providers.some((p) => p.value === d.provider)) errors.provider = fieldMessage("provider", d.accountType);
  else if (!accountTypesFor[d.provider].includes(d.accountType)) {
    errors.accountType = fieldMessage("accountType", d.accountType);
  }
  const accountNumber = normalizeAccountNumber(d.accountType, d.accountNumber);
  if (!accountPattern[d.accountType]?.test(accountNumber)) {
    errors.accountNumber = fieldMessage("accountNumber", d.accountType);
  }
  const holderName = d.holderName.trim().replace(/\s+/g, " ");
  if (holderName.length < 1 || [...holderName].length > MAX_HOLDER) {
    errors.holderName = fieldMessage("holderName", d.accountType);
  }
  const note = d.note.trim();
  if ([...note].length > MAX_NOTE) errors.note = fieldMessage("note", d.accountType);
  if (Object.keys(errors).length > 0) return { ok: false, errors };
  const input: PaymentMethodInput = {
    provider: d.provider,
    accountType: d.accountType,
    accountNumber,
    holderName,
    qrImageKey: d.qrImageKey,
    note,
    isActive: d.isActive,
  };
  if (d.id) input.id = d.id;
  return { ok: true, input };
}

/** Los medios guardados, tal como se reenvían en el PUT (reemplaza la lista completa). */
export function toInputs(methods: PaymentMethod[]): PaymentMethodInput[] {
  return methods.map((m) => ({
    id: m.id,
    provider: m.provider,
    accountType: m.accountType,
    accountNumber: m.accountNumber,
    holderName: m.holderName,
    qrImageKey: m.qrImageKey,
    note: m.note,
    isActive: m.isActive,
  }));
}

/** Lista nueva con `input` en la posición `index` (o al final si index es null). */
export function replaceAt(
  list: PaymentMethodInput[],
  index: number | null,
  input: PaymentMethodInput,
): PaymentMethodInput[] {
  if (index === null) return [...list, input];
  return list.map((m, i) => (i === index ? input : m));
}

/**
 * Error 422 VALIDATION_ERROR del PUT → campo con problema, si es del medio que
 * se está editando (`details.index`). null si es otro error.
 */
export function validationFieldError(
  err: unknown,
  index: number,
  type: AccountType,
): { field: MethodField; message: string } | null {
  if (!(err instanceof ApiError) || err.code !== "VALIDATION_ERROR") return null;
  const { index: i, field } = err.details;
  if (typeof i !== "number" || i !== index) return null;
  const known: MethodField[] = ["accountNumber", "holderName", "accountType", "note", "provider"];
  if (typeof field !== "string" || !known.includes(field as MethodField)) return null;
  return { field: field as MethodField, message: fieldMessage(field as MethodField, type) };
}

/** "300 123 4567" para celulares; el resto, tal cual. Solo para mostrar. */
export function displayAccountNumber(type: AccountType, n: string): string {
  if (type === "phone" && /^\d{10}$/.test(n)) return `${n.slice(0, 3)} ${n.slice(3, 6)} ${n.slice(6)}`;
  return n;
}

/** "Nequi · Celular", "Bancolombia · Ahorros". */
export function methodTitle(m: { provider: PaymentProvider; accountType: AccountType }): string {
  return `${providerLabel[m.provider]} · ${accountTypeLabel[m.accountType]}`;
}

/**
 * Aviso de seguridad si los datos de pago cambiaron en las últimas 24 h:
 * "Cambiaste tus datos de pago hace 5 min". null si fue antes o nunca.
 */
export function recentChangeLabel(updatedAt: string | null, now: number): string | null {
  if (!updatedAt) return null;
  const t = Date.parse(updatedAt);
  if (Number.isNaN(t)) return null;
  const ms = Math.max(0, now - t);
  if (ms >= 24 * 60 * 60 * 1000) return null;
  const minutes = Math.floor(ms / 60000);
  let ago: string;
  if (minutes < 1) ago = "hace un momento";
  else if (minutes < 60) ago = `hace ${minutes} min`;
  else {
    const hours = Math.floor(minutes / 60);
    ago = hours === 1 ? "hace 1 hora" : `hace ${hours} horas`;
  }
  return `Cambiaste tus datos de pago ${ago}`;
}
