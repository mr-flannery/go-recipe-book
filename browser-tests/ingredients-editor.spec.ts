import type { Page } from '@playwright/test';
import { test, expect } from './fixtures';
import { fillRecipeForm, submitNewRecipe } from './recipe-form';
import { uniqueId } from './unique-id';

async function focusIngredients(page: Page) {
  await page.goto('/recipes/create');
  await page.waitForFunction(() => !!(window as any).RecipeEditor?.get('ingredients'));
  await page.evaluate(() => (window as any).RecipeEditor.get('ingredients').codemirror.focus());
}

const editorText = (page: Page) => page.evaluate(() => (window as any).RecipeEditor.get('ingredients').value());

test('ingredients can be typed as plain lines and are previewed', async ({ user1Page: page }) => {
  await focusIngredients(page);
  await page.keyboard.type('Dough:\n250 g flour\n1 1/2 tsp salt\na little oil');

  const preview = page.locator('#ingredients-preview');
  await expect(preview.locator('li')).toHaveText(['250 g flour', '1 1/2 tsp salt', 'a little oil']);
  await expect(preview.locator('strong')).toHaveText(['Dough:', '250 g', '1 1/2 tsp']);

  await fillRecipeForm(page, { title: `Plain lines ${uniqueId()}`, instructions: '1. Mix' });
  await submitNewRecipe(page);

  const ingredients = page.locator('.recipe-section').filter({ has: page.getByRole('heading', { name: 'Ingredients' }) });
  await expect(ingredients.locator('li')).toHaveText(['250 g flour', '1 1/2 tsp salt', 'a little oil']);
});

test('a suggested ingredient replaces only the name in the current line', async ({ user1Page: page }) => {
  await focusIngredients(page);
  await page.keyboard.type('2 eggs\n3 tbsp salt');
  await page.keyboard.press('ArrowUp');
  await page.keyboard.press('End');
  await page.keyboard.type('\n100 g brown su');

  await page.locator('.autocomplete-item', { hasText: 'brown sugar' }).click();

  expect(await editorText(page)).toBe('2 eggs\n100 g brown sugar\n3 tbsp salt');
  await expect(page.locator('.autocomplete-popup.visible')).toHaveCount(0);
});

test('Enter starts a new line while ingredients are suggested, and the arrow keys choose one', async ({ user1Page: page }) => {
  await focusIngredients(page);
  await page.keyboard.type('200 g ric');
  const suggestions = page.locator('.autocomplete-popup.visible .autocomplete-item');
  await expect(suggestions.first()).toBeVisible();
  await page.keyboard.press('Enter');
  expect(await editorText(page)).toBe('200 g ric\n');

  await page.keyboard.type('1 ric');
  await expect(suggestions.first()).toBeVisible();
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('Enter');
  expect(await editorText(page)).toBe('200 g ric\n1 rice');
});
