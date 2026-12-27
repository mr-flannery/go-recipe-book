import { expect, type Page } from '@playwright/test';

async function expandFiltersOnMobile(page: Page): Promise<void> {
  const toggle = page.locator('.filter-toggle');
  if (await toggle.isVisible()) {
    await toggle.click();
    await page.locator('#filter-form').waitFor({ state: 'visible' });
  }
}

/**
 * Opens the recipe list restricted to a search term. Other tests add and remove recipes all the time,
 * so tests must scope the list to their own data before asserting on its contents.
 */
export async function openRecipeList(page: Page, search: string): Promise<void> {
  await page.goto(`/recipes?${new URLSearchParams({ search, page_size: '20' })}`);
  await expandFiltersOnMobile(page);
}

/** Buttons swapped in by htmx only react to clicks once the swap has settled. */
export async function waitForHtmxIdle(page: Page): Promise<void> {
  await expect(page.locator('.htmx-request, .htmx-swapping, .htmx-settling, .htmx-added')).toHaveCount(0);
}

/**
 * Runs an action on the filter form and waits for the response to the request that carries the expected
 * fields (null: field must be absent). One action can send several requests, and a delayed request from
 * an earlier action may still arrive, so waiting for just any filter response is not enough.
 */
export async function applyFilter(
  page: Page,
  action: () => Promise<void>,
  expected: Record<string, string | null>,
): Promise<void> {
  const responsePromise = page.waitForResponse(response => {
    if (new URL(response.url()).pathname !== '/recipes/filter' || response.status() !== 200) {
      return false;
    }
    const body = new URLSearchParams(response.request().postData() ?? '');
    return Object.entries(expected).every(([field, value]) => body.get(field) === value);
  });
  await action();
  await responsePromise;
  await waitForHtmxIdle(page);
}

export async function addTagFilter(
  page: Page,
  inputId: 'filter-tags' | 'filter-user-tags',
  tag: string,
  expected: Record<string, string>,
): Promise<void> {
  const input = page.locator(`#${inputId}-input`);
  await input.fill(tag);
  await applyFilter(page, () => input.press('Enter'), expected);
}

/** Asserts the exact list contents. The list is ordered newest first. */
export async function expectRecipeTitles(page: Page, titles: string[]): Promise<void> {
  await expect(page.locator('.recipe-card .recipe-title')).toHaveText(titles);
  await expect(page.locator('#total-count')).toHaveText(String(titles.length));
}
