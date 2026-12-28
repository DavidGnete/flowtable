import { describe, expect, it } from "vitest";

import { isVirtualEvent, virtualJoinLink } from "./types";

describe("virtualJoinLink", () => {
  it("muestra el dominio real del enlace", () => {
    expect(virtualJoinLink("https://meet.google.com/abc-defg-hij")).toEqual({
      href: "https://meet.google.com/abc-defg-hij",
      host: "meet.google.com",
    });
    expect(virtualJoinLink("https://us02web.zoom.us/j/123?pwd=x")?.host).toBe("us02web.zoom.us");
    expect(virtualJoinLink("  https://www.youtube.com/live/xyz  ")).toEqual({
      href: "https://www.youtube.com/live/xyz",
      host: "youtube.com",
    });
    expect(virtualJoinLink("HTTPS://Meet.Google.COM/x")?.host).toBe("meet.google.com");
  });

  it("no se deja engañar por usuario o puerto", () => {
    // "meet.google.com@evil.example" lleva a evil.example: se rechaza.
    expect(virtualJoinLink("https://meet.google.com@evil.example/x")).toBeNull();
    expect(virtualJoinLink("https://user:pass@meet.google.com/x")).toBeNull();
    expect(virtualJoinLink("https://evil.example:8443/meet.google.com")?.host).toBe("evil.example");
  });

  it("dominios con otros alfabetos se ven en punycode", () => {
    expect(virtualJoinLink("https://gооgle.com/x")?.host).toMatch(/^xn--/);
  });

  it("solo https", () => {
    expect(virtualJoinLink("http://meet.google.com/x")).toBeNull();
    expect(virtualJoinLink("javascript:alert(1)")).toBeNull();
    expect(virtualJoinLink("data:text/html,hola")).toBeNull();
    expect(virtualJoinLink("//meet.google.com/x")).toBeNull();
    expect(virtualJoinLink("meet.google.com/x")).toBeNull();
  });

  it("descarta enlaces vacíos, con espacios, sin dominio o muy largos", () => {
    expect(virtualJoinLink(null)).toBeNull();
    expect(virtualJoinLink(undefined)).toBeNull();
    expect(virtualJoinLink("")).toBeNull();
    expect(virtualJoinLink("https://meet.google.com/a b")).toBeNull();
    expect(virtualJoinLink("https://localhost/x")).toBeNull();
    expect(virtualJoinLink("https://")).toBeNull();
    expect(virtualJoinLink(`https://meet.google.com/${"a".repeat(480)}`)).toBeNull();
  });
});

describe("isVirtualEvent", () => {
  it("sin locationKind (API de N1) es presencial", () => {
    expect(isVirtualEvent({})).toBe(false);
    expect(isVirtualEvent({ locationKind: "in_person" })).toBe(false);
    expect(isVirtualEvent({ locationKind: "virtual" })).toBe(true);
  });
});
