import { fileURLToPath } from "node:url";

import { defineConfig } from "vitest/config";

// Pruebas de la lógica pura del frontend (precios, carrito, opciones, tema).
export default defineConfig({
  resolve: {
    alias: { "@": fileURLToPath(new URL(".", import.meta.url)) },
  },
  test: {
    environment: "node",
    include: ["lib/**/*.test.ts", "components/**/*.test.ts"],
  },
});
