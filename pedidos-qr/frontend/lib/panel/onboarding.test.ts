import { describe, expect, it } from "vitest";

import presets from "@/lib/theme/presets.json";

import {
  businessCopy,
  confirmStep,
  doneCount,
  emptyMarks,
  followingStep,
  initialPreset,
  isSetupComplete,
  isThemeCustomized,
  marksStorageKey,
  nextStep,
  parseMarks,
  parseTableCount,
  previousStep,
  productExamples,
  skipStep,
  stepLabel,
  stepStates,
  STEPS,
  suggestedPlace,
  tablesToCreate,
  type SetupFacts,
} from "./onboarding";

const fresh: SetupFacts = { productCount: 0, extraPointCount: 0, themeCustomized: false, isOpen: false };
const ready: SetupFacts = { productCount: 3, extraPointCount: 4, themeCustomized: true, isOpen: true };

describe("stepStates", () => {
  it("un local recién creado tiene todo pendiente", () => {
    const s = stepStates(fresh, emptyMarks);
    expect(Object.values(s)).toEqual(["todo", "todo", "todo", "todo", "todo"]);
    expect(doneCount(s)).toBe(0);
    expect(nextStep(s)).toBe("negocio");
  });

  it("todo listo con datos reales", () => {
    const s = stepStates(ready, emptyMarks);
    expect(isSetupComplete(s)).toBe(true);
    expect(nextStep(s)).toBeNull();
  });

  it("con productos, el paso del negocio cuenta como hecho", () => {
    const s = stepStates({ ...fresh, productCount: 1 }, emptyMarks);
    expect(s.negocio).toBe("done");
    expect(s.productos).toBe("done");
    expect(nextStep(s)).toBe("qr");
  });

  it("solo el QR del Local no basta, salvo que el dueño elija un solo QR", () => {
    expect(stepStates(fresh, emptyMarks).qr).toBe("todo");
    expect(stepStates(fresh, confirmStep(emptyMarks, "qr")).qr).toBe("done");
  });

  it("el estilo cuenta si cambió el tema o si el dueño lo confirmó", () => {
    expect(stepStates({ ...fresh, themeCustomized: true }, emptyMarks).estilo).toBe("done");
    expect(stepStates(fresh, confirmStep(emptyMarks, "estilo")).estilo).toBe("done");
  });

  it("abrir depende solo de que el local esté abierto", () => {
    expect(stepStates(fresh, confirmStep(emptyMarks, "abrir")).abrir).toBe("todo");
    expect(stepStates({ ...fresh, isOpen: true }, emptyMarks).abrir).toBe("done");
  });

  it("los saltados van después de los pendientes", () => {
    const m = skipStep(skipStep(emptyMarks, "negocio"), "productos");
    const s = stepStates(fresh, m);
    expect(s.negocio).toBe("skipped");
    expect(nextStep(s)).toBe("qr");
    const all = STEPS.reduce((acc, st) => skipStep(acc, st.id), emptyMarks);
    expect(nextStep(stepStates(fresh, all))).toBe("negocio");
  });

  it("un paso hecho no aparece como saltado", () => {
    const s = stepStates({ ...fresh, isOpen: true }, skipStep(emptyMarks, "abrir"));
    expect(s.abrir).toBe("done");
  });
});

describe("marcas en localStorage", () => {
  it("lee con tolerancia", () => {
    expect(parseMarks(null)).toEqual(emptyMarks);
    expect(parseMarks("no es json")).toEqual(emptyMarks);
    expect(parseMarks("[]")).toEqual({ confirmed: [], skipped: [] });
    expect(parseMarks('{"confirmed":["qr","qr","x",3],"skipped":"abrir"}')).toEqual({
      confirmed: ["qr"],
      skipped: [],
    });
  });

  it("confirmar quita el salto y no repite", () => {
    const m = confirmStep(confirmStep(skipStep(emptyMarks, "qr"), "qr"), "qr");
    expect(m).toEqual({ confirmed: ["qr"], skipped: [] });
    expect(skipStep(skipStep(emptyMarks, "qr"), "qr").skipped).toEqual(["qr"]);
  });

  it("la llave depende del local", () => {
    expect(marksStorageKey("mi-local")).toBe("pqr:empezar:mi-local");
  });
});

describe("navegación", () => {
  it("dice el número de paso", () => {
    expect(stepLabel("negocio")).toBe("Paso 1 de 5");
    expect(stepLabel("qr")).toBe("Paso 3 de 5");
  });
  it("avanza y retrocede sin salirse", () => {
    expect(followingStep("negocio")).toBe("productos");
    expect(followingStep("abrir")).toBe("abrir");
    expect(previousStep("negocio")).toBe("negocio");
    expect(previousStep("estilo")).toBe("qr");
  });
});

describe("tema", () => {
  it("el preset inicial sigue la tabla del contrato", () => {
    expect(initialPreset("restaurant")).toBe("horno");
    expect(initialPreset("bar")).toBe("barra");
    expect(initialPreset("cafe")).toBe("grano");
    expect(initialPreset("bakery")).toBe("miga");
    expect(initialPreset("store")).toBe("vitrina");
    expect(initialPreset("other")).toBe("vitrina");
    expect(initialPreset("raro")).toBe("vitrina");
  });

  it("detecta si el dueño cambió el tema", () => {
    const base = { preset: "horno", brand: presets.horno.brand };
    expect(isThemeCustomized(base, "restaurant", presets)).toBe(false);
    expect(isThemeCustomized({ ...base, brand: "#B3261E" }, "restaurant", presets)).toBe(false);
    expect(isThemeCustomized({ ...base, brand: "#123456" }, "restaurant", presets)).toBe(true);
    expect(isThemeCustomized({ preset: "miga", brand: presets.miga.brand }, "restaurant", presets)).toBe(true);
    expect(isThemeCustomized({ ...base, logoKey: "stores/x/y.jpg" }, "restaurant", presets)).toBe(true);
    expect(isThemeCustomized({ ...base, coverKey: null }, "restaurant", presets)).toBe(false);
  });
});

describe("textos por tipo de negocio", () => {
  it("da ejemplos para cada tipo y uno genérico", () => {
    expect(productExamples("restaurant").product).toBe("Pizza margarita");
    expect(productExamples("store").product).toBe("Cuaderno argollado");
    expect(productExamples("desconocido")).toEqual(productExamples("other"));
  });

  it("explica propina y preparación", () => {
    expect(businessCopy("restaurant").prepLabel).toMatch(/Cocinas/);
    expect(businessCopy("store").tipsHint).toMatch(/tiendas/);
    expect(businessCopy("otro").prepLabel).toMatch(/Alistas/);
  });

  it("sugiere dónde piden los clientes", () => {
    expect(suggestedPlace("restaurant")).toBe("tables");
    expect(suggestedPlace("bar")).toBe("bar");
    expect(suggestedPlace("cafe")).toBe("counter");
    expect(suggestedPlace("store")).toBe("single");
    expect(suggestedPlace("x")).toBe("single");
  });
});

describe("mesas", () => {
  it("crea de la 1 a la n cuando no hay mesas", () => {
    expect(tablesToCreate(["Local"], 6)).toEqual({ from: 1, to: 6 });
  });
  it("continúa después de las que ya existen", () => {
    expect(tablesToCreate(["Local", "Mesa 1", "mesa 2", "Mesa 3"], 8)).toEqual({ from: 4, to: 8 });
  });
  it("no crea nada si ya están todas o el número no sirve", () => {
    expect(tablesToCreate(["Mesa 1", "Mesa 2"], 2)).toBeNull();
    expect(tablesToCreate([], 0)).toBeNull();
    expect(tablesToCreate([], 101)).toBeNull();
    expect(tablesToCreate([], 2.5)).toBeNull();
  });
  it("lee cuántas mesas", () => {
    expect(parseTableCount(" 12 ")).toBe(12);
    expect(parseTableCount("0")).toBeNull();
    expect(parseTableCount("101")).toBeNull();
    expect(parseTableCount("cinco")).toBeNull();
  });
});
