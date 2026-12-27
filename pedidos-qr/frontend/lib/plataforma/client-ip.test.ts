import { describe, expect, it } from "vitest";

import { forwardedClientIP } from "./client-ip";

describe("forwardedClientIP", () => {
  it("toma solo la entrada más a la derecha de una cadena con varias IP", () => {
    expect(forwardedClientIP("203.0.113.9, 198.51.100.7, 192.0.2.44")).toBe("192.0.2.44");
  });

  it("quita los espacios", () => {
    expect(forwardedClientIP("  192.0.2.44  ")).toBe("192.0.2.44");
    expect(forwardedClientIP("203.0.113.9 ,   192.0.2.44 ")).toBe("192.0.2.44");
  });

  it("acepta IPv6", () => {
    expect(forwardedClientIP("2001:db8::1")).toBe("2001:db8::1");
    expect(forwardedClientIP("192.0.2.1, 2001:db8:85a3::8a2e:370:7334")).toBe("2001:db8:85a3::8a2e:370:7334");
  });

  it.each([
    "basura",
    "192.0.2.44, basura",
    "999.1.1.1",
    "192.0.2.44:8080",
    "[2001:db8::1]",
    "192.0.2.44,",
    "192.0.2.44\r\nX-Otra: 1",
    "<script>",
    "1".repeat(100),
  ])("rechaza un valor que no es IP: %j", (value) => {
    expect(forwardedClientIP(value)).toBeNull();
  });

  it("sin cabecera no devuelve nada", () => {
    expect(forwardedClientIP(null)).toBeNull();
    expect(forwardedClientIP(undefined)).toBeNull();
    expect(forwardedClientIP("")).toBeNull();
  });
});
