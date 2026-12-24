// Textos del panel en palabras del dueño.

import type { BusinessType, Fulfillment, PointKind } from "./types";

export const businessTypes: { value: BusinessType; label: string }[] = [
  { value: "restaurant", label: "Restaurante" },
  { value: "bar", label: "Bar" },
  { value: "cafe", label: "Café" },
  { value: "bakery", label: "Panadería" },
  { value: "store", label: "Tienda" },
  { value: "other", label: "Otro" },
];

export function businessTypeLabel(value: string): string {
  return businessTypes.find((b) => b.value === value)?.label ?? "Otro";
}

export const pointKinds: { value: PointKind; label: string; fulfillment: Fulfillment }[] = [
  { value: "table", label: "Mesa", fulfillment: "serve" },
  { value: "bar", label: "Barra", fulfillment: "pickup" },
  { value: "counter", label: "Mostrador", fulfillment: "pickup" },
  { value: "storefront", label: "Local completo", fulfillment: "pickup" },
];

export function pointKindLabel(kind: string): string {
  return pointKinds.find((k) => k.value === kind)?.label ?? "Punto";
}

export function fulfillmentLabel(f: Fulfillment): string {
  return f === "serve" ? "Le llevan el pedido" : "Recoge el pedido";
}

/** Slug válido de un local (el que genera la API: minúsculas, números y guiones). */
export function isValidSlug(slug: string): boolean {
  return /^[a-z0-9](?:[a-z0-9-]{0,98}[a-z0-9])?$/.test(slug);
}

export const presetInfo: { value: string; label: string; hint: string }[] = [
  { value: "horno", label: "Horno", hint: "Rojo sobre blanco. Para pizzerías y asados." },
  { value: "barra", label: "Barra", hint: "Fondo oscuro con acento lima. Para bares." },
  { value: "miga", label: "Miga", hint: "Azul sobre celeste. Para panaderías." },
  { value: "grano", label: "Grano", hint: "Verde sobre blanco. Para cafés." },
  { value: "vitrina", label: "Vitrina", hint: "Casi negro sobre blanco. Para tiendas." },
];

export const layoutInfo: { value: "fotos" | "lista" | "carta"; label: string; hint: string }[] = [
  { value: "fotos", label: "Con fotos grandes", hint: "Cuadrícula de dos columnas." },
  { value: "lista", label: "Lista con foto pequeña", hint: "Nombre y precio con miniatura." },
  { value: "carta", label: "Solo texto", hint: "Como una carta, sin fotos." },
];

export const fontInfo: { value: "editorial" | "cercana" | "directa"; label: string }[] = [
  { value: "directa", label: "Directa" },
  { value: "cercana", label: "Cercana" },
  { value: "editorial", label: "Elegante" },
];

export const radiusInfo: { value: "recto" | "suave" | "redondo"; label: string }[] = [
  { value: "recto", label: "Rectas" },
  { value: "suave", label: "Suaves" },
  { value: "redondo", label: "Redondas" },
];
