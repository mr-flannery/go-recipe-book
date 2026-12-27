import { test, expect } from './fixtures';
import { fillRecipeForm, submitNewRecipe } from './recipe-form';
import { openRecipeList } from './recipe-list';
import { uniqueId } from './unique-id';

test.describe.serial('Recipe Creation', () => {
  test('creates a new recipe and verifies it appears on overview and detail page', async ({ user1Page: page }) => {
    const runId = uniqueId();
    const testRecipe = {
      title: `Test Recipe ${runId}`,
      description: 'A delicious **test recipe** with rich flavors.',
      source: 'https://example.com/recipes/test',
      prepTime: '15',
      cookTime: '30',
      calories: '450',
      ingredients: '- 2 cups flour\n- 1 cup sugar\n- 3 eggs',
      instructions: '1. Mix dry ingredients\n2. Add eggs\n3. Bake at 350°F for 30 minutes',
    };

    // Navigate to recipe overview page
    await page.goto('/recipes');
    await expect(page.getByRole('heading', { name: 'Recipe Collection', level: 1 })).toBeVisible();

    // Navigate to create recipe page
    await Promise.all([
      page.waitForURL('/recipes/create'),
      page.getByRole('link', { name: 'Submit A Recipe' }).click(),
    ]);
    await expect(page.getByRole('heading', { name: /Submit.*Recipe/i, level: 1 })).toBeVisible();

    await fillRecipeForm(page, testRecipe);
    await submitNewRecipe(page);

    // Verify we're on the recipe detail page with correct content
    await expect(page.getByRole('heading', { name: testRecipe.title, level: 1 })).toBeVisible();
    // Description is rendered as markdown in its own section
    await expect(page.getByRole('heading', { name: 'Description', level: 2 })).toBeVisible();
    await expect(page.locator('.recipe-section').filter({ hasText: 'Description' }).getByText('test recipe')).toBeVisible();
    // Source is a URL, so it should be rendered as a link
    await expect(page.locator('.recipe-source a[href="https://example.com/recipes/test"]')).toBeVisible();
    await expect(page.locator('.recipe-meta').getByText(`${testRecipe.prepTime} min`)).toBeVisible();
    await expect(page.locator('.recipe-meta').getByText(`${testRecipe.cookTime} min`)).toBeVisible();
    await expect(page.locator('.recipe-meta .meta-item .meta-value').getByText(testRecipe.calories)).toBeVisible();
    await expect(page.getByText('2 cups flour')).toBeVisible();
    await expect(page.getByText('Mix dry ingredients')).toBeVisible();

    // Verify the new recipe appears in the list
    await openRecipeList(page, runId);
    await expect(page.getByText(testRecipe.title, { exact: true })).toBeVisible();

    // Click on the recipe to navigate to its detail page
    await Promise.all([
      page.waitForURL(/\/recipes\/\d+/),
      page.getByText(testRecipe.title, { exact: true }).click(),
    ]);

    // Verify the recipe details again
    await expect(page.getByRole('heading', { name: testRecipe.title, level: 1 })).toBeVisible();
  });
});
