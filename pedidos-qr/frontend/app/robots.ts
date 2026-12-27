import type { MetadataRoute } from "next";
import { connection } from "next/server";

import { robotsFor } from "@/lib/plataforma/seo";

// robots.txt: permite indexar solo con APP_ENV=production; en cualquier otro
// ambiente, Disallow: /. Se lee el ambiente al pedirlo, no al compilar.
export default async function robots(): Promise<MetadataRoute.Robots> {
  await connection();
  return robotsFor();
}
