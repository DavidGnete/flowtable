// De la llave guardada en products.image_key a una URL. En desarrollo las
// imágenes salen de public/images; en la fase 4 la base será CloudFront.

const KEY = /^[a-z0-9][a-z0-9/_-]*\.(svg|jpg|jpeg|png|webp)$/;
const BASE = (process.env.NEXT_PUBLIC_IMAGE_BASE_URL ?? "/images").replace(/\/$/, "");

export function imageURL(key: string | null): string | null {
  if (!key || !KEY.test(key) || key.includes("..")) return null;
  return `${BASE}/${key}`;
}
