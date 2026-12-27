import type { APIRequestContext } from '@playwright/test';

export type RecipeInput = {
  title: string;
  description?: string;
  source?: string;
  prepTime?: string;
  cookTime?: string;
  calories?: string;
  ingredients?: string;
  instructions?: string;
  tags?: string[];
};

export const PAGINATION_SEED = {
  title: 'Pagination Seed Recipe',
  count: 65,
};

export async function logIn(api: APIRequestContext, user: { email: string; password: string }): Promise<void> {
  const response = await api.post('/login', { form: { email: user.email, password: user.password } });
  if (!response.ok() || new URL(response.url()).pathname !== '/') {
    throw new Error(`Login failed for ${user.email}: ${response.status()} at ${response.url()}`);
  }
}

/**
 * Creates a recipe by posting the create form directly, without a browser. The JSON upload API is not
 * used because it cannot set tags and its configured key always creates recipes as the admin.
 */
export async function createRecipe(api: APIRequestContext, recipe: RecipeInput): Promise<string> {
  const response = await api.post('/recipes/create', {
    multipart: {
      title: recipe.title,
      description: recipe.description ?? '',
      source: recipe.source ?? '',
      preptime: recipe.prepTime ?? '10',
      cooktime: recipe.cookTime ?? '20',
      calories: recipe.calories ?? '300',
      ingredients: recipe.ingredients ?? '- 1 cup rice',
      instructions: recipe.instructions ?? '1. Cook rice',
      tags: (recipe.tags ?? []).join(','),
    },
    maxRedirects: 0,
  });
  const recipeId = response.headers()['location']?.match(/^\/recipes\/(\d+)$/)?.[1];
  if (!recipeId) {
    throw new Error(`Creating recipe "${recipe.title}" failed: ${response.status()} ${await response.text()}`);
  }
  return recipeId;
}

export async function ensurePaginationSeed(api: APIRequestContext): Promise<void> {
  const response = await api.get('/recipes', { params: { search: PAGINATION_SEED.title } });
  const existing = (await response.text()).match(/id="total-count">(\d+)</)?.[1];
  if (existing === undefined) {
    throw new Error(`Could not read the recipe count from /recipes (status ${response.status()})`);
  }
  for (let i = Number(existing); i < PAGINATION_SEED.count; i++) {
    await createRecipe(api, { title: `${PAGINATION_SEED.title} ${i + 1}` });
  }
}

export async function resetListPreferences(api: APIRequestContext): Promise<void> {
  const responses = [
    await api.post('/api/preferences/page-size', { form: { page_size: '20' } }),
    await api.post('/api/preferences/view-mode', { form: { view_mode: 'grid' } }),
  ];
  for (const response of responses) {
    if (!response.ok()) {
      throw new Error(`Resetting preferences failed: ${response.status()} at ${response.url()}`);
    }
  }
}
