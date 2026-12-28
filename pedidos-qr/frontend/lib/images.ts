// De la llave guardada en products.image_key a una URL.
// - `demo/...`: imágenes de ejemplo, en public/images (o NEXT_PUBLIC_IMAGE_BASE_URL).
// - `stores/...` y `events/...`: fotos que suben los dueños de lugares y de
//   eventos; las sirve la API en /api/public/images/ (contracts.md N2.4).
// En la fase 4 la base será CloudFront.

const KEY = /^[a-z0-9][a-z0-9/_-]*\.(svg|jpg|jpeg|png|webp)$/;
const BASE = (process.env.NEXT_PUBLIC_IMAGE_BASE_URL ?? "/images").replace(/\/$/, "");
const UPLOADS_BASE = "/api/public/images";

export function imageURL(key: string | null): string | null {
  if (!key || !KEY.test(key) || key.includes("..") || key.includes("//")) return null;
  if (key.startsWith("stores/") || key.startsWith("events/")) return `${UPLOADS_BASE}/${key}`;
  return `${BASE}/${key}`;
}
