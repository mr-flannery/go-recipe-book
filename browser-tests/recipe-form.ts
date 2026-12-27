import type { Page } from '@playwright/test';
import type { RecipeInput } from './api';
import { fillToastEditor } from './editor-helpers';

/** Fills the create or edit form. Tags are added to the ones already present; omitted fields are left as they are. */
export async function fillRecipeForm(page: Page, recipe: RecipeInput): Promise<void> {
  const fields: [string, string | undefined][] = [
    ['#title', recipe.title],
    ['#description', recipe.description],
    ['#source', recipe.source],
    ['#preptime', recipe.prepTime],
    ['#cooktime', recipe.cookTime],
    ['#calories', recipe.calories],
  ];
  for (const [selector, value] of fields) {
    if (value !== undefined) {
      await page.locator(selector).fill(value);
    }
  }
  if (recipe.ingredients !== undefined) {
    await fillToastEditor(page, 'ingredients-editor', recipe.ingredients);
  }
  if (recipe.instructions !== undefined) {
    await fillToastEditor(page, 'instructions-editor', recipe.instructions);
  }
  for (const tag of recipe.tags ?? []) {
    await page.locator('#tags-input').fill(tag);
    await page.locator('#tags-input').press('Enter');
  }
}

/** Submits the create form and returns the id of the new recipe. */
export async function submitNewRecipe(page: Page): Promise<string> {
  await Promise.all([
    page.waitForURL(/\/recipes\/\d+$/),
    page.getByRole('button', { name: 'Submit' }).click(),
  ]);
  return page.url().match(/\/recipes\/(\d+)$/)![1];
}

export async function openLiveTagInput(page: Page, tagInputId: 'author-tags' | 'user-tags'): Promise<void> {
  // The page reloads after each change, and the input only handles Enter once the DOM is ready.
  await page.waitForLoadState('domcontentloaded');
  await page.locator(`#${tagInputId}-add-btn`).click();
  await page.locator(`#${tagInputId}-input`).waitFor({ state: 'visible' });
}
