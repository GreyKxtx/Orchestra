export type Unit = "g" | "kg" | "ml" | "l" | "tsp" | "tbsp" | "piece";

export interface Ingredient {
  name: string;
  amount: number;
  unit: Unit;
}

export interface Recipe {
  id: string;
  title: string;
  minutes: number;
  servings: number;
  tags: string[];
  ingredients: Ingredient[];
  steps: string[];
}
