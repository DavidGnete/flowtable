import { describe, expect, it } from "vitest";

import { normalize, searchRegions, toSuggestions } from "./search";

const all = toSuggestions({
  cities: [
    { slug: "medellin", name: "Medellín", summary: "", coverKey: null, department: { slug: "antioquia", name: "Antioquia" } },
    { slug: "guatape", name: "Guatapé", summary: "", coverKey: null, department: { slug: "antioquia", name: "Antioquia" } },
    { slug: "la-union-valle", name: "La Unión", summary: "", coverKey: null, department: { slug: "valle", name: "Valle del Cauca" } },
  ],
  departments: [{ slug: "antioquia", name: "Antioquia", cityCount: 2 }],
});

describe("searchRegions", () => {
  it("no distingue tildes ni mayúsculas", () => {
    expect(normalize("  MEDELLÍN ")).toBe("medellin");
    expect(searchRegions("medellin", all)[0].slug).toBe("medellin");
    expect(searchRegions("GUATAPE", all)[0].slug).toBe("guatape");
  });

  it("encuentra por otra palabra del nombre", () => {
    expect(searchRegions("union", all).map((s) => s.slug)).toEqual(["la-union-valle"]);
  });

  it("pone primero las ciudades y luego los departamentos", () => {
    const res = searchRegions("antioquia", all);
    expect(res[0]).toMatchObject({ slug: "antioquia", kind: "department" });
    // Las ciudades de Antioquia también salen, por su departamento.
    expect(res.map((s) => s.slug)).toContain("medellin");
  });

  it("sin coincidencias devuelve vacío; sin texto, las primeras", () => {
    expect(searchRegions("bogota", all)).toEqual([]);
    expect(searchRegions("", all, 2)).toHaveLength(2);
  });

  it("describe cada sugerencia", () => {
    expect(all.find((s) => s.slug === "medellin")?.detail).toBe("Antioquia");
    expect(all.find((s) => s.slug === "antioquia")?.detail).toBe("Departamento · 2 ciudades y pueblos");
  });
});
