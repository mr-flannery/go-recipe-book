import { expect, test } from '@playwright/test';
import { logIn } from './api';
import { TEST_USERS } from './test-users';

test.describe('German browser', () => {
  test.use({ locale: 'de-DE' });

  test('shows German to visitors', async ({ page }) => {
    await page.goto('/recipes');
    await expect(page.locator('html')).toHaveAttribute('lang', 'de');
    await expect(page.getByRole('heading', { name: 'Rezeptsammlung' })).toBeVisible();
  });

  test('validates forms in German', async ({ page }) => {
    await page.goto('/register');
    await page.getByRole('button', { name: 'Registrierung anfragen' }).click();
    await expect(page.getByText('Bitte ausfüllen: Benutzername')).toBeVisible();
  });
});

test('user can choose the language on the account page', async ({ page }) => {
  await logIn(page.request, TEST_USERS.changesLanguage);
  await page.goto('/account');

  await page.getByRole('button', { name: 'Deutsch' }).click();
  await expect(page.getByRole('heading', { name: 'Kontoeinstellungen' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Deutsch' })).toHaveAttribute('aria-pressed', 'true');

  await page.getByRole('button', { name: 'English' }).click();
  await expect(page.getByRole('heading', { name: 'Account Settings' })).toBeVisible();

  await page.getByRole('button', { name: 'Deutsch' }).click();
  await expect(page.getByRole('heading', { name: 'Kontoeinstellungen' })).toBeVisible();
  await page.goto('/logout');
  await page.goto('/login');
  await expect(page.getByRole('button', { name: 'Anmelden', exact: true })).toBeVisible();
});
