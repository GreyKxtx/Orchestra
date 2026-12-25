import { describe, expect, it } from "vitest";

import type { Recipe } from "../api/types";
import { allTags, filterRecipes } from "./filter";

function recipe(title: string, tags: string[], ...ingredients: string[]): Recipe {
  return {
    id: title,
    title,
    minutes: 10,
    servings: 2,
    tags,
    ingredients: ingredients.map((name) => ({ name, amount: 1, unit: "piece" })),
    steps: [],
  };
}

const all = [
  recipe("Борщ", ["суп", "обед"], "свёкла", "капуста"),
  recipe("Щи", ["суп"], "капуста"),
  recipe("Сырники", ["завтрак"], "творог", "яйцо"),
];

describe("filterRecipes", () => {
  it("gives everything without a query", () => {
    expect(filterRecipes(all, "  ", [])).toHaveLength(3);
  });

  it("looks into ingredients and does not tell е from ё", () => {
    expect(filterRecipes(all, "свекла", []).map((r) => r.title)).toEqual(["Борщ"]);
  });

  it("needs every word and every tag", () => {
    expect(filterRecipes(all, "капуста борщ", ["суп"])).toHaveLength(1);
    expect(filterRecipes(all, "капуста", ["суп", "завтрак"])).toHaveLength(0);
  });
});

describe("allTags", () => {
  it("puts the most used first", () => {
    expect(allTags(all)).toEqual(["суп", "завтрак", "обед"]);
  });
});
