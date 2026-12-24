import { describe, expect, it } from "vitest";

import { imageURL } from "@/lib/images";
import { catalogWith } from "@/lib/test-fixtures";

import presets from "./presets.json";
import { safeLayout, themeStyle } from "./style";

const theme = catalogWith().theme;

describe("themeStyle", () => {
  it("convierte el tema en variables --t-*", () => {
    const s = themeStyle(theme) as Record<string, string>;
    expect(s["--t-brand"]).toBe("#b3261e");
    expect(s["--t-on-brand"]).toBe("#ffffff");
    expect(s["--t-radius"]).toBe("10px");
    expect(s["--t-font-title"]).toContain("--font-archivo");
  });

  it("nunca escribe un valor que no sea #rrggbb o una opción conocida", () => {
    const evil = {
      ...theme,
      brand: "red;}body{display:none",
      text: "url(javascript:alert(1))",
      radius: "9999px" as never,
      font: "comic" as never,
    };
    const s = themeStyle(evil) as Record<string, string>;
    expect(s["--t-brand"]).toBe(presets.vitrina.brand);
    expect(s["--t-text"]).toBe(presets.vitrina.text);
    expect(s["--t-radius"]).toBe("10px");
    for (const v of Object.values(s)) {
      expect(v).not.toMatch(/[;{}]|url\(|javascript/i);
    }
  });

  it("usa el par de letras de cada opción", () => {
    const s = themeStyle({ ...theme, font: "editorial" }) as Record<string, string>;
    expect(s["--t-font-title"]).toContain("--font-fraunces");
    expect(s["--t-font-body"]).toContain("--font-work-sans");
  });
});

describe("safeLayout", () => {
  it("cae en carta (sin imágenes de relleno) ante valores desconocidos", () => {
    expect(safeLayout("fotos")).toBe("fotos");
    expect(safeLayout("lista")).toBe("lista");
    expect(safeLayout("grid")).toBe("carta");
  });
});

describe("imageURL", () => {
  it("arma la URL solo con llaves seguras", () => {
    expect(imageURL("demo/pizza-margarita.svg")).toBe("/images/demo/pizza-margarita.svg");
    expect(imageURL(null)).toBeNull();
    expect(imageURL("../secreto.svg")).toBeNull();
    expect(imageURL("https://otro.com/x.jpg")).toBeNull();
    expect(imageURL("demo/x.html")).toBeNull();
  });
});
