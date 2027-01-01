import { createRecipe } from './api';
import { test, expect } from './fixtures';
import { fillRecipeForm, submitNewRecipe } from './recipe-form';
import { uniqueId } from './unique-id';

test('the instructions show the amounts of the ingredients', async ({ page, user1Api }) => {
  const recipeId = await createRecipe(user1Api, {
    title: `Inline amounts ${uniqueId()}`,
    ingredients: '- 2 cups flour\n- 7 g yeast',
    instructions: '1. Mix half of the flour with the yeast\n2. Add the remaining flour',
  });
  await page.goto(`/recipes/${recipeId}`);

  const steps = page.locator('#recipe-texts ol li');
  await expect(steps).toHaveText(['Mix half of the flour (1 cup) with the yeast (7 g)', 'Add the remaining flour (1 cup)']);

  await page.getByRole('button', { name: 'Metric' }).click();
  await expect(steps).toHaveText(['Mix half of the flour (1 cup / 120 g) with the yeast (7 g)', 'Add the remaining flour (1 cup / 120 g)']);
});

test('authors can choose the ingredient if it is unclear', async ({ user1Page: page }) => {
  await page.goto('/recipes/create');
  await page.waitForFunction(() => !!(window as any).RecipeEditor?.get('instructions'));
  await fillRecipeForm(page, {
    title: `Unclear amounts ${uniqueId()}`,
    ingredients: 'Dough:\n500 g flour\n\nSauce:\n50 g flour',
    instructions: '1. Sift the flour',
  });

  const preview = page.locator('#instructions-preview');
  await expect(preview.locator('li')).toHaveText(['Sift the flour']);
  await preview.getByRole('button', { name: '50 g flour (Sauce)' }).click();

  await expect(preview.locator('li')).toHaveText(['Sift the flour (50 g)']);
  await expect(preview.locator('.unclear-mention')).toHaveCount(0);
  expect(await page.evaluate(() => (window as any).RecipeEditor.get('instructions').value())).toBe('1. Sift the {flour|Sauce}');

  await submitNewRecipe(page);
  await expect(page.locator('#recipe-texts ol li')).toHaveText(['Sift the flour (50 g)']);
});
