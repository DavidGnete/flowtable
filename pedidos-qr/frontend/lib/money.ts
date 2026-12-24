// Dinero: siempre centavos enteros (regla 6). Esto solo da formato.

const cop = new Intl.NumberFormat("es-CO", {
  style: "currency",
  currency: "COP",
  minimumFractionDigits: 0,
  maximumFractionDigits: 0,
});

/** formatCOP(2_800_000) → "$28.000". Sin decimales ni espacio tras el signo. */
export function formatCOP(cents: number): string {
  return cop.format(Math.round(cents / 100)).replace(/\s/g, "");
}

/** "+$4.000" para el precio de una opción; vacío si no suma nada. */
export function formatExtra(cents: number): string {
  return cents > 0 ? `+${formatCOP(cents)}` : "";
}
