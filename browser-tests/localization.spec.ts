import { expect, test } from '@playwright/test';

test.describe('German browser', () => {
  test.use({ locale: 'de-DE' });

  test('shows German until the visitor switches to English', async ({ page }) => {
    await page.goto('/recipes?page_size=10');
    await expect(page.locator('html')).toHaveAttribute('lang', 'de');
    await expect(page.getByRole('heading', { name: 'Rezeptsammlung' })).toBeVisible();

    await page.getByRole('button', { name: 'English' }).click();
    await expect(page.getByRole('heading', { name: 'Recipe Collection' })).toBeVisible();
    await expect(page).toHaveURL(/\/recipes\?page_size=10$/);

    await page.goto('/login');
    await expect(page.getByRole('button', { name: 'Sign In' })).toBeVisible();
  });

  test('validates forms in German', async ({ page }) => {
    await page.goto('/register');
    await page.getByRole('button', { name: 'Registrierung anfragen' }).click();
    await expect(page.getByText('Bitte ausfüllen: Benutzername')).toBeVisible();
  });
});

test('English browser can switch to German', async ({ page }) => {
  await page.goto('/login');
  await page.getByRole('button', { name: 'Deutsch' }).click();
  await expect(page.getByRole('button', { name: 'Anmelden', exact: true })).toBeVisible();
});
