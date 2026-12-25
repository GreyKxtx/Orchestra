import { useMemo, useState } from "react";

import type { Recipe } from "./api/types";
import { RecipeCard } from "./components/RecipeCard";
import { RecipeForm } from "./components/RecipeForm";
import { RecipePage } from "./components/RecipePage";
import { SearchBar } from "./components/SearchBar";
import { TagList } from "./components/TagList";
import { useDebounced } from "./hooks/useDebounced";
import { useRecipes } from "./hooks/useRecipes";
import { allTags, filterRecipes } from "./lib/filter";

type View = { name: "list" } | { name: "recipe"; id: string } | { name: "new" };

export function App() {
  const { recipes, state, error, reload, add, remove } = useRecipes();
  const [view, setView] = useState<View>({ name: "list" });
  const [query, setQuery] = useState("");
  const [tags, setTags] = useState<string[]>([]);
  const search = useDebounced(query, 200);

  const shown = useMemo(() => filterRecipes(recipes, search, tags), [recipes, search, tags]);
  const known = useMemo(() => allTags(recipes), [recipes]);

  function toggleTag(tag: string) {
    setTags((old) => (old.includes(tag) ? old.filter((t) => t !== tag) : [...old, tag]));
  }

  async function save(recipe: Omit<Recipe, "id">) {
    const saved = await add(recipe);
    setView({ name: "recipe", id: saved.id });
  }

  if (view.name === "new") {
    return (
      <main className="page">
        <RecipeForm onSave={save} onCancel={() => setView({ name: "list" })} />
      </main>
    );
  }

  const open = view.name === "recipe" ? recipes.find((r) => r.id === view.id) : undefined;
  if (open) {
    return (
      <main className="page">
        <RecipePage
          recipe={open}
          onBack={() => setView({ name: "list" })}
          onRemove={async () => {
            await remove(open.id);
            setView({ name: "list" });
          }}
        />
      </main>
    );
  }

  return (
    <main className="page">
      <header className="page-head">
        <h1>Рецепты</h1>
        <button type="button" className="primary" onClick={() => setView({ name: "new" })}>
          Новый рецепт
        </button>
      </header>
      <SearchBar value={query} onChange={setQuery} />
      <TagList tags={known} chosen={tags} onToggle={toggleTag} />
      {state === "loading" && <p className="muted">Загружаем…</p>}
      {state === "failed" && (
        <p role="alert">
          Не удалось загрузить рецепты: {error}{" "}
          <button type="button" onClick={reload}>
            Повторить
          </button>
        </p>
      )}
      {state === "ready" && shown.length === 0 && (
        <p className="muted">{recipes.length === 0 ? "Рецептов пока нет." : "Ничего не нашлось."}</p>
      )}
      <ul className="cards">
        {shown.map((recipe) => (
          <li key={recipe.id}>
            <RecipeCard recipe={recipe} onOpen={() => setView({ name: "recipe", id: recipe.id })} />
          </li>
        ))}
      </ul>
    </main>
  );
}
