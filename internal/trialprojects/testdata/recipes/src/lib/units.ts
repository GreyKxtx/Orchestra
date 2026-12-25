import type { Ingredient, Unit } from "../api/types";

export const unitNames: Record<Unit, string> = {
  g: "г",
  kg: "кг",
  ml: "мл",
  l: "л",
  tsp: "ч. л.",
  tbsp: "ст. л.",
  piece: "шт.",
};

const larger: Partial<Record<Unit, { unit: Unit; from: number }>> = {
  g: { unit: "kg", from: 1000 },
  ml: { unit: "l", from: 1000 },
  tsp: { unit: "tbsp", from: 3 },
};

/** The ingredient for another number of servings, in a unit that reads well. */
export function scale(ingredient: Ingredient, from: number, to: number): Ingredient {
  const amount = (ingredient.amount * to) / from;
  const step = larger[ingredient.unit];
  if (step && amount >= step.from) {
    return { ...ingredient, amount: round(amount / step.from), unit: step.unit };
  }
  return { ...ingredient, amount: round(amount) };
}

function round(amount: number): number {
  if (amount >= 100) {
    return Math.round(amount);
  }
  return Math.round(amount * 100) / 100;
}

export function formatIngredient(ingredient: Ingredient): string {
  const amount = ingredient.amount.toLocaleString("ru", { maximumFractionDigits: 2 });
  return `${amount} ${unitNames[ingredient.unit]}`;
}

/** "45 мин", "1 ч", "1 ч 20 мин" */
export function formatMinutes(minutes: number): string {
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  const parts = [];
  if (hours > 0) {
    parts.push(`${hours} ч`);
  }
  if (rest > 0 || hours === 0) {
    parts.push(`${rest} мин`);
  }
  return parts.join(" ");
}
