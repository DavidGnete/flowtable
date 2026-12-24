import type { NextConfig } from "next";

// En desarrollo, /api/* se reenvía a la API en Go para trabajar bajo un solo
// dominio, como en producción (docs/ARQUITECTURA.md).
const apiURL = process.env.API_INTERNAL_URL ?? "http://localhost:8080";

const nextConfig: NextConfig = {
  poweredByHeader: false,
  cacheComponents: true,
  partialPrefetching: true,
  reactCompiler: true,
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
  // Deja que un celular en la misma red local use el servidor de desarrollo
  // (WEB_BIND=0.0.0.0). Solo aplica a `next dev`.
  allowedDevOrigins: ["192.168.*.*", "10.*.*.*", "172.*.*.*"],
  async rewrites() {
    return [{ source: "/api/:path*", destination: `${apiURL}/api/:path*` }];
  },
};

export default nextConfig;
