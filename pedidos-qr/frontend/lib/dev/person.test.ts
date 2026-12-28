import { describe, expect, it } from "vitest";

import {
  activeDevLink,
  clearDevPersonCookie,
  devNavLinks,
  devPersonCookie,
  devPersonHeadersFrom,
  devPersonsEnabled,
  findDevPerson,
  isDevPersonId,
  parseDevPersons,
} from "./person";

const LAURA = "0f8fad5b-d9cb-469f-a165-70867728950e";
const ADMIN = "7c9e6679-7425-40de-944b-e07fc1f90ae7";
const env = (vars: Record<string, string>) => vars as unknown as NodeJS.ProcessEnv;
const DEV = env({ APP_ENV: "development" });
const PROD = env({ APP_ENV: "production" });

describe("devPersonsEnabled", () => {
  it("solo en desarrollo", () => {
    expect(devPersonsEnabled(DEV)).toBe(true);
    expect(devPersonsEnabled(PROD)).toBe(false);
    expect(devPersonsEnabled(env({}))).toBe(false);
    expect(devPersonsEnabled(env({ APP_ENV: "staging" }))).toBe(false);
  });
});

describe("isDevPersonId", () => {
  it("acepta solo UUID", () => {
    expect(isDevPersonId(LAURA)).toBe(true);
    expect(isDevPersonId(LAURA.toUpperCase())).toBe(true);
    expect(isDevPersonId("")).toBe(false);
    expect(isDevPersonId("laura")).toBe(false);
    expect(isDevPersonId(`${LAURA}\r\nX-Evil: 1`)).toBe(false);
    expect(isDevPersonId(undefined)).toBe(false);
    expect(isDevPersonId(42)).toBe(false);
  });
});

describe("devPersonHeadersFrom", () => {
  it("reenvía X-Dev-Person en desarrollo", () => {
    expect(devPersonHeadersFrom(LAURA, DEV)).toEqual({ "X-Dev-Person": LAURA });
    expect(devPersonHeadersFrom(LAURA.toUpperCase(), DEV)).toEqual({ "X-Dev-Person": LAURA });
  });

  it("no reenvía nada fuera de desarrollo", () => {
    expect(devPersonHeadersFrom(LAURA, PROD)).toEqual({});
    expect(devPersonHeadersFrom(LAURA, env({}))).toEqual({});
  });

  it("ignora una cookie que no es UUID", () => {
    expect(devPersonHeadersFrom("no-es-uuid", DEV)).toEqual({});
    expect(devPersonHeadersFrom(undefined, DEV)).toEqual({});
    expect(devPersonHeadersFrom(null, DEV)).toEqual({});
  });
});

describe("cookie dev_person", () => {
  it("path /, SameSite=Lax y el id en minúsculas", () => {
    const c = devPersonCookie(LAURA.toUpperCase());
    expect(c.startsWith(`dev_person=${LAURA};`)).toBe(true);
    expect(c).toContain("Path=/");
    expect(c).toContain("SameSite=Lax");
    expect(c).toMatch(/Max-Age=\d+/);
  });

  it("no escribe un valor que no es UUID", () => {
    expect(() => devPersonCookie("x; Domain=evil.example")).toThrow();
  });

  it("borrar la cookie la vence", () => {
    expect(clearDevPersonCookie()).toBe("dev_person=; Path=/; Max-Age=0; SameSite=Lax");
  });
});

describe("parseDevPersons y findDevPerson", () => {
  const body = {
    persons: [
      { id: LAURA, name: "Laura (prueba)", isAdmin: false },
      { id: ADMIN.toUpperCase(), name: " Admin (prueba) ", isAdmin: true },
      { id: "malo", name: "Sin id" },
      { id: "3b241101-e2bb-4255-8caf-4136c566a962", name: "" },
      null,
      { id: "6ba7b810-9dad-11d1-80b4-00c04fd430c8", name: "Sofía (prueba)", isAdmin: "sí" },
    ],
  };

  it("se queda solo con las válidas", () => {
    expect(parseDevPersons(body)).toEqual([
      { id: LAURA, name: "Laura (prueba)", isAdmin: false },
      { id: ADMIN, name: "Admin (prueba)", isAdmin: true },
      { id: "6ba7b810-9dad-11d1-80b4-00c04fd430c8", name: "Sofía (prueba)", isAdmin: false },
    ]);
  });

  it("respuestas raras dan lista vacía", () => {
    expect(parseDevPersons(null)).toEqual([]);
    expect(parseDevPersons({})).toEqual([]);
    expect(parseDevPersons({ persons: "x" })).toEqual([]);
  });

  it("encuentra la persona de la cookie", () => {
    const persons = parseDevPersons(body);
    expect(findDevPerson(persons, ADMIN)?.name).toBe("Admin (prueba)");
    expect(findDevPerson(persons, ADMIN.toUpperCase())?.isAdmin).toBe(true);
    expect(findDevPerson(persons, "0c2b7a1e-0000-4000-8000-000000000000")).toBeNull();
    expect(findDevPerson(persons, undefined)).toBeNull();
  });
});

describe("devNavLinks", () => {
  const laura = { id: LAURA, name: "Laura (prueba)", isAdmin: false };
  const admin = { id: ADMIN, name: "Admin (prueba)", isAdmin: true };
  const hrefs = (l: { href: string }[]) => l.map((x) => x.href);

  it("Inicio, Publicar y Mi panel para cualquier persona (o ninguna)", () => {
    expect(hrefs(devNavLinks(laura, DEV))).toEqual(["/", "/publicar", "/panel"]);
    expect(hrefs(devNavLinks(null, DEV))).toEqual(["/", "/publicar", "/panel"]);
  });

  it("Admin solo si la persona es admin", () => {
    expect(hrefs(devNavLinks(admin, DEV))).toEqual(["/", "/publicar", "/panel", "/admin"]);
    expect(devNavLinks(laura, DEV).some((l) => l.label === "Admin")).toBe(false);
  });

  it("nada fuera de desarrollo, aunque sea admin", () => {
    expect(devNavLinks(admin, PROD)).toEqual([]);
    expect(devNavLinks(admin, env({}))).toEqual([]);
  });

  it("marca el enlace de la pantalla actual", () => {
    const links = devNavLinks(admin, DEV);
    expect(activeDevLink(links, "/")).toBe("/");
    expect(activeDevLink(links, "/medellin")).toBeNull();
    expect(activeDevLink(links, "/panel/lugares/fonda-la-palma")).toBe("/panel");
    expect(activeDevLink(links, "/admin")).toBe("/admin");
    expect(activeDevLink(links, "/administrar")).toBeNull();
  });
});
