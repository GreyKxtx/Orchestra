import type { Recipe } from "../api/types";
import { formatMinutes } from "../lib/units";

interface Props {
  recipe: Recipe;
  onOpen: () => void;
}

export function RecipeCard({ recipe, onOpen }: Props) {
  return (
    <button type="button" className="card" onClick={onOpen}>
      <span className="card-title">{recipe.title}</span>
      <span className="muted">
        {formatMinutes(recipe.minutes)} · {recipe.ingredients.length} прод.
      </span>
      {recipe.tags.length > 0 && <span className="card-tags">{recipe.tags.join(", ")}</span>}
    </button>
  );
}
