import { useState } from "react";

import type { Recipe } from "../api/types";
import { formatIngredient, formatMinutes, scale } from "../lib/units";

interface Props {
  recipe: Recipe;
  onBack: () => void;
  onRemove: () => Promise<void>;
}

export function RecipePage({ recipe, onBack, onRemove }: Props) {
  const [servings, setServings] = useState(recipe.servings);
  const [failed, setFailed] = useState(false);

  async function remove() {
    if (!window.confirm(`Удалить рецепт «${recipe.title}»?`)) {
      return;
    }
    try {
      await onRemove();
    } catch {
      setFailed(true);
    }
  }

  return (
    <article>
      <button type="button" onClick={onBack}>
        ← К списку
      </button>
      <h1>{recipe.title}</h1>
      <p className="muted">{formatMinutes(recipe.minutes)}</p>

      <div className="servings">
        <span>Порций:</span>
        <button type="button" aria-label="Меньше" disabled={servings <= 1} onClick={() => setServings(servings - 1)}>
          −
        </button>
        <output>{servings}</output>
        <button type="button" aria-label="Больше" onClick={() => setServings(servings + 1)}>
          +
        </button>
      </div>

      <h2>Продукты</h2>
      <ul>
        {recipe.ingredients.map((ingredient) => (
          <li key={ingredient.name}>
            {ingredient.name} — {formatIngredient(scale(ingredient, recipe.servings, servings))}
          </li>
        ))}
      </ul>

      <h2>Как готовить</h2>
      <ol>
        {recipe.steps.map((step, index) => (
          <li key={index}>{step}</li>
        ))}
      </ol>

      <button type="button" className="danger" onClick={remove}>
        Удалить
      </button>
      {failed && <p role="alert">Не удалось удалить рецепт.</p>}
    </article>
  );
}
