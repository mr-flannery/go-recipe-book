import type { Locator, Page } from '@playwright/test';
import { PAGINATION_SEED } from './api';
import { test, expect } from './fixtures';
import { openRecipeList, waitForHtmxIdle } from './recipe-list';

const HEADER = '#pagination-control';
const FOOTER = '#pagination-footer';
const LAST_PAGE = Math.ceil(PAGINATION_SEED.count / 20);

async function expectActivePage(page: Page, pageNumber: number): Promise<void> {
  for (const control of [HEADER, FOOTER]) {
    await expect(page.locator(`${control} .pagination-page.current`)).toHaveText(String(pageNumber));
  }
  await waitForHtmxIdle(page);
}

function pageButton(page: Page, control: string, pageNumber: number): Locator {
  return page.locator(control).getByRole('button', { name: String(pageNumber), exact: true });
}

// The seed recipes are created in global-setup.ts.
test.describe('Pagination Controls', () => {
  test.beforeEach(async ({ user1Page: page }) => {
    await openRecipeList(page, PAGINATION_SEED.title);
    await expect(page.locator('#total-count')).toHaveText(String(PAGINATION_SEED.count));
    await expectActivePage(page, 1);
  });

  test.describe('Header and Footer Pagination', () => {
    test('both pagination controls are visible on page load', async ({ user1Page: page }) => {
      await expect(page.locator(HEADER)).toBeVisible();
      await expect(page.locator(FOOTER)).toBeVisible();
    });

    test('clicking page number in header updates both controls', async ({ user1Page: page }) => {
      await pageButton(page, HEADER, 2).click();
      await expectActivePage(page, 2);
    });

    test('clicking page number in footer updates both controls', async ({ user1Page: page }) => {
      await pageButton(page, FOOTER, 2).click();
      await expectActivePage(page, 2);
    });
  });

  test.describe('Navigation Buttons', () => {
    test('first page button navigates to page 1', async ({ user1Page: page }) => {
      await pageButton(page, HEADER, 3).click();
      await expectActivePage(page, 3);

      await page.locator(`${HEADER} .pagination-first`).click();
      await expectActivePage(page, 1);
    });

    test('last page button navigates to final page', async ({ user1Page: page }) => {
      await page.locator(`${HEADER} .pagination-last`).click();
      await expectActivePage(page, LAST_PAGE);
    });

    test('previous button decrements page', async ({ user1Page: page }) => {
      await pageButton(page, HEADER, 3).click();
      await expectActivePage(page, 3);

      await page.locator(`${HEADER} .pagination-prev`).click();
      await expectActivePage(page, 2);
    });

    test('next button increments page', async ({ user1Page: page }) => {
      await page.locator(`${HEADER} .pagination-next`).click();
      await expectActivePage(page, 2);
    });

    test('navigation buttons not visible on first page for going back', async ({ user1Page: page }) => {
      await expect(page.locator(`${HEADER} .pagination-first`)).not.toBeVisible();
      await expect(page.locator(`${HEADER} .pagination-prev`)).not.toBeVisible();
    });

    test('navigation buttons not visible on last page for going forward', async ({ user1Page: page }) => {
      await page.locator(`${HEADER} .pagination-last`).click();
      await expectActivePage(page, LAST_PAGE);

      await expect(page.locator(`${HEADER} .pagination-next`)).not.toBeVisible();
      await expect(page.locator(`${HEADER} .pagination-last`)).not.toBeVisible();
    });
  });

  test.describe('Page Size Change', () => {
    test.beforeEach(async ({ user1Page: page }) => {
      // The page size is saved per user, and all workers share the user.
      await page.route('**/api/preferences/page-size', route => route.fulfill({ status: 200 }));
    });

    async function changePageSize(page: Page, pageSize: string): Promise<void> {
      await page.locator('#page-size-select').selectOption(pageSize);
      await expect(page.locator('#page-size-control')).toHaveAttribute('data-current-page-size', pageSize);
      await expect(page.locator('#page-size-select')).toHaveValue(pageSize);
    }

    test('changing page size preserves approximate position in list', async ({ user1Page: page }) => {
      await pageButton(page, HEADER, 3).click();
      await expectActivePage(page, 3);

      // Page 3 starts at item 41, which is on page 1 (items 1-50) with page size 50.
      await changePageSize(page, '50');
      await expectActivePage(page, 1);
    });

    test('changing page size on page 1 stays on page 1', async ({ user1Page: page }) => {
      await changePageSize(page, '50');
      await expectActivePage(page, 1);
    });
  });
});
