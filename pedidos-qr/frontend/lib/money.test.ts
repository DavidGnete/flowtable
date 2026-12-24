import { describe, expect, it } from "vitest";

import { formatCOP, formatExtra } from "./money";

describe("formatCOP", () => {
  it.each([
    [2_800_000, "$28.000"],
    [6_200_000, "$62.000"],
    [0, "$0"],
    [150_000_000, "$1.500.000"],
    [150, "$2"], // redondeo al peso
  ])("%i centavos → %s", (cents, want) => {
    expect(formatCOP(cents)).toBe(want);
  });
});

describe("formatExtra", () => {
  it("muestra el signo + y oculta los ceros", () => {
    expect(formatExtra(400_000)).toBe("+$4.000");
    expect(formatExtra(0)).toBe("");
  });
});
