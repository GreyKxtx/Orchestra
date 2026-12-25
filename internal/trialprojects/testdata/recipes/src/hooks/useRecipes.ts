import { useCallback, useEffect, useState } from "react";

import { createRecipe, deleteRecipe, fetchRecipes } from "../api/client";
import type { Recipe } from "../api/types";

type LoadState = "loading" | "ready" | "failed";

export function useRecipes() {
  const [recipes, setRecipes] = useState<Recipe[]>([]);
  const [state, setState] = useState<LoadState>("loading");
  const [error, setError] = useState("");
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const abort = new AbortController();
    setState("loading");
    fetchRecipes(abort.signal)
      .then((list) => {
        setRecipes(list);
        setState("ready");
      })
      .catch((err: unknown) => {
        if (abort.signal.aborted) {
          return;
        }
        setError(err instanceof Error ? err.message : String(err));
        setState("failed");
      });
    return () => abort.abort();
  }, [attempt]);

  const reload = useCallback(() => setAttempt((n) => n + 1), []);

  const add = useCallback(async (recipe: Omit<Recipe, "id">) => {
    const saved = await createRecipe(recipe);
    setRecipes((old) => [saved, ...old]);
    return saved;
  }, []);

  const remove = useCallback(async (id: string) => {
    await deleteRecipe(id);
    setRecipes((old) => old.filter((r) => r.id !== id));
  }, []);

  return { recipes, state, error, reload, add, remove };
}
