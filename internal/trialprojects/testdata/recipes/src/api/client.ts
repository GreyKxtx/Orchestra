import type { Recipe } from "./types";

const base = (import.meta.env.VITE_API_URL ?? "").replace(/\/$/, "");

export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const response = await fetch(`${base}/api${path}`, {
    ...init,
    headers: { "Content-Type": "application/json", ...init.headers },
  });
  if (!response.ok) {
    throw new ApiError(response.status, `сервер ответил ${response.status}`);
  }
  if (response.status === 204) {
    return undefined as T;
  }
  return (await response.json()) as T;
}

export function fetchRecipes(signal?: AbortSignal): Promise<Recipe[]> {
  return request<Recipe[]>("/recipes", { signal });
}

export function createRecipe(recipe: Omit<Recipe, "id">): Promise<Recipe> {
  return request<Recipe>("/recipes", { method: "POST", body: JSON.stringify(recipe) });
}

export function deleteRecipe(id: string): Promise<void> {
  return request<void>(`/recipes/${encodeURIComponent(id)}`, { method: "DELETE" });
}
