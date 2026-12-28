import { describe, expect, it } from "vitest";

import { imageURL } from "./images";

describe("imageURL", () => {
  it("sirve las imágenes de ejemplo desde /images", () => {
    expect(imageURL("demo/pizza.jpg")).toBe("/images/demo/pizza.jpg");
  });

  it("sirve las fotos subidas desde la API", () => {
    const key = "stores/0b7c8f0e-1a2b-4c3d-8e9f-001122334455/5f1d2c3b-aaaa-4bbb-8ccc-0123456789ab.jpg";
    expect(imageURL(key)).toBe(`/api/public/images/${key}`);
  });

  it("sirve las fotos de eventos desde la API", () => {
    const key = "events/0b7c8f0e-1a2b-4c3d-8e9f-001122334455/5f1d2c3b-aaaa-4bbb-8ccc-0123456789ab.jpg";
    expect(imageURL(key)).toBe(`/api/public/images/${key}`);
  });

  it.each([
    null,
    "events/../x.jpg",
    "events//x.jpg",
    "",
    "../secreto.jpg",
    "stores/../x.jpg",
    "stores//x.jpg",
    "/etc/passwd.jpg",
    "demo/foto.gif",
    "Demo/Foto.JPG",
    "demo/foto.jpg?x=1",
    "https://otro.com/a.jpg",
  ])("rechaza %s", (key) => {
    expect(imageURL(key)).toBeNull();
  });
});
