import { test, expect } from './fixtures';
import { fillRecipeForm } from './recipe-form';
import { uniqueId } from './unique-id';

test('pressing Ctrl+Enter repeatedly creates a single recipe', async ({ user1Page: page }) => {
  let submissions = 0;
  await page.route('**/recipes/create', async (route) => {
    if (route.request().method() === 'POST') {
      submissions++;
      await new Promise((resolve) => setTimeout(resolve, 1000));
    }
    await route.continue();
  });

  const title = `Double Submit ${uniqueId()}`;
  await page.goto('/recipes/create');
  await fillRecipeForm(page, { title, ingredients: '- 1 egg', instructions: '1. Cook it' });

  // Checked inside the page, because locators wait for the pending navigation.
  const isLocked = await page.evaluate(() => {
    for (let i = 0; i < 3; i++) {
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true, bubbles: true }));
    }
    return document.querySelector<HTMLButtonElement>('button[form="recipe-form"]')!.disabled;
  });
  expect(isLocked).toBe(true);

  await page.waitForURL(/\/recipes\/\d+$/);
  await expect(page.getByRole('heading', { name: title, level: 1 })).toBeVisible();
  expect(submissions).toBe(1);
});

test('the form can be submitted after fixing a validation error', async ({ user1Page: page }) => {
  await page.goto('/recipes/create');
  const submit = page.getByRole('button', { name: 'Submit' });
  await submit.click();
  await expect(page.getByText('Recipe Title is required')).toBeVisible();
  await expect(submit).toBeEnabled();
});
