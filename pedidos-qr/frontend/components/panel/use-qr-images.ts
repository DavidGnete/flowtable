"use client";

import { useEffect, useState } from "react";

import { getQRImage } from "@/lib/panel/api";
import type { Point } from "@/lib/panel/types";

/**
 * URLs locales (blob:) de los PNG de los QR. Se piden con fetch porque la API
 * del panel exige X-Store-Slug, que un <img src> no puede mandar. La llave
 * incluye el token: al regenerar un QR se pide la imagen nueva.
 */
export function useQRImages(slug: string, points: Point[]): Record<string, string> {
  const [urls, setUrls] = useState<Record<string, string>>({});
  const wanted = points.map((p) => `${p.id}:${p.qrToken}`).join(",");

  useEffect(() => {
    let alive = true;
    const created: string[] = [];
    const list = wanted ? wanted.split(",").map((s) => s.split(":")) : [];
    Promise.all(
      list.map(async ([id, token]) => {
        try {
          const blob = await getQRImage(slug, id);
          if (!alive) return null;
          const url = URL.createObjectURL(blob);
          created.push(url);
          return [`${id}:${token}`, url] as const;
        } catch {
          return null;
        }
      }),
    ).then((pairs) => {
      if (!alive) return;
      const next: Record<string, string> = {};
      for (const p of pairs) if (p) next[p[0]] = p[1];
      setUrls(next);
    });
    return () => {
      alive = false;
      created.forEach((u) => URL.revokeObjectURL(u));
    };
  }, [slug, wanted]);

  return urls;
}

export function qrKey(p: Point): string {
  return `${p.id}:${p.qrToken}`;
}
