import type { Product, PublicCatalog } from "@/lib/catalog/types";

// Catálogo de prueba: una pizza con tamaño obligatorio y adiciones opcionales.

export const pizza: Product = {
  id: "p-pizza",
  name: "Margarita",
  description: "",
  priceCents: 2_800_000,
  imageKey: "demo/pizza-margarita.svg",
  isAvailable: true,
  isAgeRestricted: false,
  modifierGroups: [
    {
      id: "g-size",
      name: "Tamaño",
      minSelect: 1,
      maxSelect: 1,
      modifiers: [
        { id: "m-personal", name: "Personal", priceCents: 0, isAvailable: true },
        { id: "m-mediana", name: "Mediana", priceCents: 800_000, isAvailable: true },
        { id: "m-familiar", name: "Familiar", priceCents: 1_600_000, isAvailable: false },
      ],
    },
    {
      id: "g-extras",
      name: "Adiciones",
      minSelect: 0,
      maxSelect: 2,
      modifiers: [
        { id: "m-hongos", name: "Champiñones", priceCents: 400_000, isAvailable: true },
        { id: "m-tocineta", name: "Tocineta", priceCents: 500_000, isAvailable: true },
        { id: "m-queso", name: "Queso extra", priceCents: 450_000, isAvailable: true },
      ],
    },
  ],
};

export const soda: Product = {
  id: "p-soda",
  name: "Gaseosa",
  description: "",
  priceCents: 500_000,
  imageKey: null,
  isAvailable: true,
  isAgeRestricted: false,
  modifierGroups: [],
};

export const soldOut: Product = { ...soda, id: "p-agotado", name: "Cuatro quesos", isAvailable: false };

export function catalogWith(...products: Product[]): PublicCatalog {
  return {
    store: {
      name: "Prueba",
      businessType: "restaurant",
      currency: "COP",
      isOpen: true,
      acceptsTips: false,
      acceptsOnline: false,
      acceptsCounter: true,
      hasPreparation: true,
    },
    theme: {
      preset: "horno",
      brand: "#b3261e",
      onBrand: "#ffffff",
      background: "#f4f6f7",
      surface: "#ffffff",
      text: "#1b1f22",
      muted: "#586067",
      border: "#d9dee1",
      font: "directa",
      radius: "suave",
      layout: "fotos",
    },
    point: { label: "Mesa 1", kind: "table", fulfillment: "serve", showLabel: true },
    categories: [{ id: "c1", name: "Todo", products }],
  };
}
