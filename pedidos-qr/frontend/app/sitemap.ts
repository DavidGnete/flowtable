import type { MetadataRoute } from "next";
import { connection } from "next/server";

import { getSitemap } from "@/lib/plataforma/api.server";
import { buildSitemap } from "@/lib/plataforma/seo";

// sitemap.xml: solo lo publicado (GET /public/sitemap), más / y /descubrir.
// Se arma al pedirlo, no al compilar: la API no existe durante el build.
export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  await connection();
  const res = await getSitemap();
  return buildSitemap(res.kind === "ok" ? res.data.entries : []);
}
