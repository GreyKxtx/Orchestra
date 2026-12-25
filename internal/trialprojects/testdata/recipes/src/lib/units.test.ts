import { describe, expect, it } from "vitest";

import { formatIngredient, formatMinutes, scale } from "./units";

describe("scale", () => {
  it("counts for another number of servings", () => {
    expect(scale({ name: "мука", amount: 200, unit: "g" }, 4, 2)).toEqual({ name: "мука", amount: 100, unit: "g" });
  });

  it("takes a larger unit when there is enough", () => {
    expect(scale({ name: "мука", amount: 500, unit: "g" }, 2, 6)).toEqual({ name: "мука", amount: 1.5, unit: "kg" });
    expect(scale({ name: "соль", amount: 1, unit: "tsp" }, 1, 3)).toEqual({ name: "соль", amount: 1, unit: "tbsp" });
  });

  it("rounds small amounts to hundredths", () => {
    expect(scale({ name: "яйцо", amount: 1, unit: "piece" }, 3, 1).amount).toBe(0.33);
  });
});

describe("format", () => {
  it("writes amounts and times the Russian way", () => {
    expect(formatIngredient({ name: "мука", amount: 1.5, unit: "kg" })).toBe("1,5 кг");
    expect(formatMinutes(45)).toBe("45 мин");
    expect(formatMinutes(60)).toBe("1 ч");
    expect(formatMinutes(80)).toBe("1 ч 20 мин");
  });
});
