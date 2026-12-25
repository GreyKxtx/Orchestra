import { useState, type FormEvent } from "react";

import type { Ingredient, Recipe, Unit } from "../api/types";
import { unitNames } from "../lib/units";

interface Props {
  onSave: (recipe: Omit<Recipe, "id">) => Promise<void>;
  onCancel: () => void;
}

const emptyIngredient: Ingredient = { name: "", amount: 1, unit: "piece" };

export function RecipeForm({ onSave, onCancel }: Props) {
  const [title, setTitle] = useState("");
  const [minutes, setMinutes] = useState(30);
  const [servings, setServings] = useState(2);
  const [tags, setTags] = useState("");
  const [steps, setSteps] = useState("");
  const [ingredients, setIngredients] = useState<Ingredient[]>([emptyIngredient]);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  function change(index: number, part: Partial<Ingredient>) {
    setIngredients((old) => old.map((item, i) => (i === index ? { ...item, ...part } : item)));
  }

  async function submit(event: FormEvent) {
    event.preventDefault();
    const filled = ingredients.filter((i) => i.name.trim() !== "");
    if (filled.length === 0) {
      setError("Добавьте хотя бы один продукт.");
      return;
    }
    setSaving(true);
    setError("");
    try {
      await onSave({
        title: title.trim(),
        minutes,
        servings,
        tags: splitBy(tags, ","),
        steps: splitBy(steps, "\n"),
        ingredients: filled,
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : "Не удалось сохранить.");
      setSaving(false);
    }
  }

  return (
    <form className="form" onSubmit={submit}>
      <h1>Новый рецепт</h1>
      <label>
        Название
        <input required value={title} onChange={(e) => setTitle(e.target.value)} />
      </label>
      <div className="form-row">
        <label>
          Минут
          <input type="number" min={1} value={minutes} onChange={(e) => setMinutes(e.target.valueAsNumber || 1)} />
        </label>
        <label>
          Порций
          <input type="number" min={1} value={servings} onChange={(e) => setServings(e.target.valueAsNumber || 1)} />
        </label>
      </div>
      <label>
        Метки через запятую
        <input value={tags} onChange={(e) => setTags(e.target.value)} />
      </label>

      <fieldset>
        <legend>Продукты</legend>
        {ingredients.map((ingredient, index) => (
          <div className="form-row" key={index}>
            <input
              aria-label="Продукт"
              value={ingredient.name}
              onChange={(e) => change(index, { name: e.target.value })}
            />
            <input
              aria-label="Количество"
              type="number"
              min={0}
              step="any"
              value={ingredient.amount}
              onChange={(e) => change(index, { amount: e.target.valueAsNumber || 0 })}
            />
            <select
              aria-label="Единица"
              value={ingredient.unit}
              onChange={(e) => change(index, { unit: e.target.value as Unit })}
            >
              {Object.entries(unitNames).map(([unit, name]) => (
                <option key={unit} value={unit}>
                  {name}
                </option>
              ))}
            </select>
          </div>
        ))}
        <button type="button" onClick={() => setIngredients((old) => [...old, emptyIngredient])}>
          Ещё продукт
        </button>
      </fieldset>

      <label>
        Шаги, каждый с новой строки
        <textarea rows={8} value={steps} onChange={(e) => setSteps(e.target.value)} />
      </label>
      {error && <p role="alert">{error}</p>}
      <div className="form-row">
        <button type="submit" className="primary" disabled={saving}>
          {saving ? "Сохраняем…" : "Сохранить"}
        </button>
        <button type="button" onClick={onCancel}>
          Отмена
        </button>
      </div>
    </form>
  );
}

function splitBy(text: string, separator: string): string[] {
  return text
    .split(separator)
    .map((part) => part.trim())
    .filter(Boolean);
}
