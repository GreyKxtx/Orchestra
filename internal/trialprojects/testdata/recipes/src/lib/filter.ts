import type { Recipe } from "../api/types";

/** Lower case, and one letter for the two that people mix up. */
export function normalize(text: string): string {
  return text.trim().toLowerCase().replaceAll("ё", "е");
}

/** Recipes that have every chosen tag and every word of the query. */
export function filterRecipes(recipes: Recipe[], query: string, tags: string[]): Recipe[] {
  const words = normalize(query).split(/\s+/).filter(Boolean);
  return recipes.filter((recipe) => {
    if (!tags.every((tag) => recipe.tags.includes(tag))) {
      return false;
    }
    const text = normalize([recipe.title, ...recipe.ingredients.map((i) => i.name)].join(" "));
    return words.every((word) => text.includes(word));
  });
}

/** All tags, the most used first. */
export function allTags(recipes: Recipe[]): string[] {
  const counts = new Map<string, number>();
  for (const tag of recipes.flatMap((r) => r.tags)) {
    counts.set(tag, (counts.get(tag) ?? 0) + 1);
  }
  return [...counts.entries()].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0], "ru")).map(([tag]) => tag);
}
