// Textos que cambian según el tipo de negocio. Es el único lugar donde el
// frontend mira business_type (regla 10: solo valores iniciales y textos).

const menuBusinesses = new Set(["restaurant", "bar", "cafe", "bakery"]);

/** "Carta" para comida y bebida; "Catálogo" para cualquier otro comercio. */
export function catalogTitle(businessType: string): string {
  return menuBusinesses.has(businessType) ? "Carta" : "Catálogo";
}

export function productCount(n: number): string {
  return n === 1 ? "1 producto" : `${n} productos`;
}
