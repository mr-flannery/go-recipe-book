import { expect, test } from '@playwright/test';
import { createRecipe, logIn } from './api';
import { ADMIN_USER, TEST_USERS } from './test-users';
import { uniqueId } from './unique-id';

test('recipe language can be switched and a translation requested', async ({ page }) => {
  await logIn(page.request, TEST_USERS.approved1);
  const title = `Rice ${uniqueId()}`;
  const recipeId = await createRecipe(page.request, { title });
  const languages = page.getByRole('navigation', { name: 'Language of the recipe' });

  await page.goto(`/recipes/${recipeId}`);
  await expect(languages.getByRole('link', { name: 'English' })).toHaveAttribute('aria-current', 'true');

  await languages.getByRole('link', { name: 'Deutsch' }).click();
  await expect(languages.getByRole('link', { name: 'Deutsch' })).toHaveAttribute('aria-current', 'true');
  await expect(page.locator('html')).toHaveAttribute('lang', 'en');
  await expect(page.getByRole('heading', { name: title })).toBeVisible();
  await expect(page.getByText('This recipe is not available in German yet.')).toBeVisible();

  await page.getByRole('button', { name: 'Translate' }).click();
  await expect(page.getByText('The translation has been requested')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Translate' })).toHaveCount(0);
});

test('admins can follow a requested translation', async ({ page, playwright, baseURL }) => {
  const user = await playwright.request.newContext({ baseURL });
  await logIn(user, TEST_USERS.approved1);
  const title = `Rice ${uniqueId()}`;
  const recipeId = await createRecipe(user, { title });
  await user.post(`/recipes/${recipeId}/translations/de`);
  await user.dispose();

  await logIn(page.request, ADMIN_USER);
  await page.goto('/admin');
  await page.getByRole('link', { name: 'Translation Jobs' }).click();
  const job = page.getByRole('row', { name: title });
  await expect(job).toContainText(TEST_USERS.approved1.username);
  await expect(job).toContainText('German');
  await expect(job).toContainText('pending');
});

test('author can correct the detected language', async ({ page }) => {
  await logIn(page.request, TEST_USERS.approved1);
  const recipeId = await createRecipe(page.request, { title: `Rice ${uniqueId()}` });

  await page.goto(`/recipes/${recipeId}/update`);
  await page.getByLabel('Language').selectOption('German');
  await page.getByRole('button', { name: 'Update' }).click();
  await page.waitForURL(`/recipes/${recipeId}?lang=de`);

  const languages = page.getByRole('navigation', { name: 'Language of the recipe' });
  await expect(languages.getByRole('link', { name: 'Deutsch' })).toHaveAttribute('aria-current', 'true');
  await expect(page.getByText('not available')).toHaveCount(0);
});

test('visitors are asked to sign in to have a recipe translated', async ({ page, request }) => {
  await logIn(request, TEST_USERS.approved1);
  const recipeId = await createRecipe(request, { title: `Rice ${uniqueId()}` });

  await page.goto(`/recipes/${recipeId}?lang=de`);
  await expect(page.getByRole('button', { name: 'Translate' })).toHaveCount(0);
  await expect(page.getByText('to have it translated.')).toBeVisible();
});
