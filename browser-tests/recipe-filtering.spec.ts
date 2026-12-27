import { createRecipe, PAGINATION_SEED } from './api';
import { test, expect } from './fixtures';
import { openLiveTagInput } from './recipe-form';
import { addTagFilter, applyFilter, expectRecipeTitles, openRecipeList } from './recipe-list';
import { uniqueId } from './unique-id';

test.describe.serial('Recipe Filtering', () => {
  let runId: string;
  let veggie: string;
  let meat: string;
  let dessert: string;
  let veggieId: string;
  let meatId: string;

  test.beforeAll(async ({ user1Api }) => {
    runId = uniqueId();
    veggie = `Filter Test Veggie Quick ${runId}`;
    meat = `Filter Test Meat Slow ${runId}`;
    dessert = `Filter Test Dessert LowCal ${runId}`;

    veggieId = await createRecipe(user1Api, {
      title: veggie,
      prepTime: '5',
      cookTime: '10',
      calories: '200',
      ingredients: '- 1 cup vegetables',
      tags: ['vegetarian', 'quick'],
    });
    meatId = await createRecipe(user1Api, {
      title: meat,
      prepTime: '30',
      cookTime: '120',
      calories: '800',
      ingredients: `- 1 lb beef-${runId}`,
      tags: ['meat', 'slow-cook'],
    });
    await createRecipe(user1Api, {
      title: dessert,
      prepTime: '15',
      cookTime: '0',
      calories: '150',
      ingredients: '- 1 cup fruit',
      tags: ['dessert', 'healthy', 'quick'],
    });
  });

  test.describe('Text Search Filter', () => {
    test('filters recipes by title search', async ({ user1Page: page }) => {
      await openRecipeList(page, runId);
      await expectRecipeTitles(page, [dessert, meat, veggie]);

      const search = `Veggie Quick ${runId}`;
      await applyFilter(page, () => page.locator('#search').fill(search), { search });

      await expectRecipeTitles(page, [veggie]);
    });

    test('filters recipes by ingredient search', async ({ user1Page: page }) => {
      await openRecipeList(page, runId);

      const search = `beef-${runId}`;
      await applyFilter(page, () => page.locator('#search').fill(search), { search });

      await expectRecipeTitles(page, [meat]);
    });
  });

  test.describe('Author Tag Filter', () => {
    test('filters recipes by single author tag', async ({ user1Page: page }) => {
      await openRecipeList(page, runId);

      await addTagFilter(page, 'filter-tags', 'vegetarian', { search: runId, tags: 'vegetarian' });

      await expectRecipeTitles(page, [veggie]);
    });

    test('filters recipes by multiple author tags (AND logic)', async ({ user1Page: page }) => {
      await openRecipeList(page, runId);

      await addTagFilter(page, 'filter-tags', 'quick', { search: runId, tags: 'quick' });
      await expectRecipeTitles(page, [dessert, veggie]);

      await addTagFilter(page, 'filter-tags', 'vegetarian', { search: runId, tags: 'quick,vegetarian' });
      await expectRecipeTitles(page, [veggie]);
    });

    test('removing a tag filter updates results', async ({ user1Page: page }) => {
      await openRecipeList(page, runId);

      await addTagFilter(page, 'filter-tags', 'dessert', { search: runId, tags: 'dessert' });
      await expectRecipeTitles(page, [dessert]);

      const dessertTag = page.locator('#filter-tags-container .tag').filter({ hasText: 'dessert' });
      await applyFilter(page, () => dessertTag.locator('.tag-remove').click(), { search: runId, tags: '' });
      await expectRecipeTitles(page, [dessert, meat, veggie]);
    });
  });

  test.describe('Numeric Filters', () => {
    const numericFilters = [
      { name: 'calories less than value', field: 'calories', op: 'lt', value: '200', expected: () => [dessert] },
      { name: 'calories less than or equal to value', field: 'calories', op: 'lte', value: '200', expected: () => [dessert, veggie] },
      { name: 'prep time greater than or equal to value', field: 'prep_time', op: 'gte', value: '15', expected: () => [dessert, meat] },
      { name: 'cook time equals value', field: 'cook_time', op: 'eq', value: '120', expected: () => [meat] },
    ];

    for (const { name, field, op, value, expected } of numericFilters) {
      test(`filters by ${name}`, async ({ user1Page: page }) => {
        await openRecipeList(page, runId);

        await page.locator(`#${field}_value`).fill(value);
        await applyFilter(page, async () => { await page.locator(`#${field}_op`).selectOption(op); }, {
          search: runId,
          [`${field}_op`]: op,
          [`${field}_value`]: value,
        });

        await expectRecipeTitles(page, expected());
      });
    }
  });

  test.describe('User Tag Filter', () => {
    test('user can filter by personal tags', async ({ user1Page: page }) => {
      await page.goto(`/recipes/${veggieId}`);
      await openLiveTagInput(page, 'user-tags');
      await page.locator('#user-tags-input').fill('my-favorite');
      await page.locator('#user-tags-input').press('Enter');
      await expect(page.locator('#user-tags-container .tag').filter({ hasText: 'my-favorite' })).toBeVisible();

      await openRecipeList(page, runId);
      await expectRecipeTitles(page, [dessert, meat, veggie]);
      await addTagFilter(page, 'filter-user-tags', 'my-favorite', { search: runId, user_tags: 'my-favorite' });

      await expectRecipeTitles(page, [veggie]);
    });

    test('user tag filter only shows for logged-in users', async ({ page }) => {
      await openRecipeList(page, runId);

      await expect(page.locator('#filter-tags-input')).toBeVisible();
      await expect(page.locator('#filter-user-tags-input')).not.toBeVisible();
    });

    test('user tags are personal and do not affect other users filter', async ({ user1Page, user2Page }) => {
      await user1Page.goto(`/recipes/${meatId}`);
      await openLiveTagInput(user1Page, 'user-tags');
      await user1Page.locator('#user-tags-input').fill('user1-filter-test');
      await user1Page.locator('#user-tags-input').press('Enter');
      await expect(user1Page.locator('#user-tags-container .tag').filter({ hasText: 'user1-filter-test' })).toBeVisible();

      await openRecipeList(user2Page, runId);
      await expectRecipeTitles(user2Page, [dessert, meat, veggie]);
      await addTagFilter(user2Page, 'filter-user-tags', 'user1-filter-test', {
        search: runId,
        user_tags: 'user1-filter-test',
      });

      await expectRecipeTitles(user2Page, []);
    });
  });

  test.describe('Combined Filters', () => {
    test('combines text search with tag filter', async ({ user1Page: page }) => {
      await openRecipeList(page, '');

      await applyFilter(page, () => page.locator('#search').fill(runId), { search: runId });
      await expectRecipeTitles(page, [dessert, meat, veggie]);

      await addTagFilter(page, 'filter-tags', 'healthy', { search: runId, tags: 'healthy' });
      await expectRecipeTitles(page, [dessert]);
    });

    test('combines tag filter with calorie filter', async ({ user1Page: page }) => {
      await openRecipeList(page, runId);

      await addTagFilter(page, 'filter-tags', 'quick', { search: runId, tags: 'quick' });
      await expectRecipeTitles(page, [dessert, veggie]);

      await page.locator('#calories_value').fill('200');
      await applyFilter(page, async () => { await page.locator('#calories_op').selectOption('gte'); }, {
        search: runId,
        tags: 'quick',
        calories_op: 'gte',
        calories_value: '200',
      });
      await expectRecipeTitles(page, [veggie]);
    });
  });

  test.describe('Recipe Count Indicator', () => {
    test('count shows 0 when no recipes match filter', async ({ user1Page: page }) => {
      await openRecipeList(page, runId);
      await expect(page.locator('#total-count')).toHaveText('3');

      const search = `nonexistent-${runId}`;
      await applyFilter(page, () => page.locator('#search').fill(search), { search });

      await expectRecipeTitles(page, []);
    });
  });

  test.describe('Authored By Me Filter', () => {
    let authorRunId: string;
    let user1Recipe: string;
    let user2Recipe: string;

    test.beforeAll(async ({ user1Api, user2Api }) => {
      authorRunId = uniqueId();
      user1Recipe = `User1 Recipe ${authorRunId}`;
      user2Recipe = `User2 Recipe ${authorRunId}`;
      await createRecipe(user1Api, { title: user1Recipe });
      await createRecipe(user2Api, { title: user2Recipe });
    });

    test('filters to show only recipes authored by current user', async ({ user1Page: page }) => {
      await openRecipeList(page, authorRunId);
      await expectRecipeTitles(page, [user2Recipe, user1Recipe]);

      await applyFilter(page, () => page.locator('#authored_by_me').check(), { search: authorRunId, authored_by_me: '1' });

      await expectRecipeTitles(page, [user1Recipe]);
    });

    test('unchecking filter shows all recipes again', async ({ user1Page: page }) => {
      await openRecipeList(page, authorRunId);

      await applyFilter(page, () => page.locator('#authored_by_me').check(), { search: authorRunId, authored_by_me: '1' });
      await expectRecipeTitles(page, [user1Recipe]);

      await applyFilter(page, () => page.locator('#authored_by_me').uncheck(), { search: authorRunId, authored_by_me: null });
      await expectRecipeTitles(page, [user2Recipe, user1Recipe]);
    });

    test('clear button resets authored by me checkbox', async ({ user1Page: page }) => {
      await openRecipeList(page, authorRunId);

      await applyFilter(page, () => page.locator('#authored_by_me').check(), { search: authorRunId, authored_by_me: '1' });
      await expect(page.locator('#authored_by_me')).toBeChecked();

      await applyFilter(page, () => page.getByRole('button', { name: 'Clear' }).click(), { search: '', authored_by_me: null });
      await expect(page.locator('#authored_by_me')).not.toBeChecked();
    });

    test('authored by me filter only shows for logged-in users', async ({ page }) => {
      await openRecipeList(page, authorRunId);

      await expect(page.locator('#search')).toBeVisible();
      await expect(page.locator('#authored_by_me')).not.toBeVisible();
    });

    test('user2 sees only their recipes when filtering', async ({ user2Page: page }) => {
      await openRecipeList(page, authorRunId);
      await expectRecipeTitles(page, [user2Recipe, user1Recipe]);

      await applyFilter(page, () => page.locator('#authored_by_me').check(), { search: authorRunId, authored_by_me: '1' });

      await expectRecipeTitles(page, [user2Recipe]);
    });
  });

  test.describe('Clear Filter', () => {
    test('clear button resets all filters', async ({ user1Page: page }) => {
      await openRecipeList(page, runId);

      await addTagFilter(page, 'filter-tags', 'vegetarian', { search: runId, tags: 'vegetarian' });
      await page.locator('#calories_op').selectOption('lt');
      await applyFilter(page, () => page.locator('#calories_value').fill('500'), {
        search: runId,
        tags: 'vegetarian',
        calories_op: 'lt',
        calories_value: '500',
      });
      await expectRecipeTitles(page, [veggie]);

      await applyFilter(page, () => page.getByRole('button', { name: 'Clear' }).click(), {
        search: '',
        tags: '',
        calories_op: '',
        calories_value: '',
      });

      await expect(page.locator('#search')).toHaveValue('');
      await expect(page.locator('#calories_op')).toHaveValue('');
      await expect(page.locator('#calories_value')).toHaveValue('');
      await expect(page.locator('#filter-tags-container .tag')).toHaveCount(0);
    });

    test('clearing filter shows the first page of all recipes again', async ({ user1Page: page }) => {
      await openRecipeList(page, runId);
      await expectRecipeTitles(page, [dessert, meat, veggie]);

      await applyFilter(page, () => page.getByRole('button', { name: 'Clear' }).click(), { search: '' });

      await expect(page.locator('.recipe-card')).toHaveCount(20);
      // Other tests change the total, but the pagination seed is always there.
      const total = Number(await page.locator('#total-count').textContent());
      expect(total).toBeGreaterThanOrEqual(PAGINATION_SEED.count);
    });
  });
});
