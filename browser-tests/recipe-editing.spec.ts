import type { Page } from '@playwright/test';
import { test, expect } from './fixtures';
import { fillRecipeForm, submitNewRecipe } from './recipe-form';
import { uniqueId } from './unique-id';

async function removeAllTags(page: Page, expectedCount: number): Promise<void> {
  const tags = page.locator('#tags-container .tag');
  await expect(tags).toHaveCount(expectedCount);
  for (let remaining = expectedCount; remaining > 0; remaining--) {
    await tags.first().locator('.tag-remove').click();
    await expect(tags).toHaveCount(remaining - 1);
  }
}

test.describe.serial('Recipe Editing', () => {
  test('author can create, edit, save changes, and non-author cannot edit', async ({ user1Page, user2Page }) => {
    const runId = uniqueId();
    const testRecipe = {
      title: `Edit Test Recipe ${runId}`,
      description: 'A simple **rice recipe** for beginners.',
      source: 'https://example.com/rice-recipe',
      prepTime: '10',
      cookTime: '20',
      calories: '300',
      ingredients: '- 1 cup rice\n- 2 cups water',
      instructions: '1. Boil water\n2. Add rice\n3. Simmer for 20 minutes',
      tags: ['dinner', 'easy'],
    };

    // User 1 creates a recipe
    await user1Page.goto('/recipes/create');
    await fillRecipeForm(user1Page, testRecipe);
    const recipeId = await submitNewRecipe(user1Page);

    // Verify author sees Edit button
    await expect(user1Page.getByRole('link', { name: 'Edit' })).toBeVisible();

    // Non-author (user2) views the same recipe - should NOT see Edit button
    await user2Page.goto(`/recipes/${recipeId}`);
    await expect(user2Page.getByRole('heading', { name: testRecipe.title, level: 1 })).toBeVisible();
    await expect(user2Page.getByRole('link', { name: 'Edit' })).not.toBeVisible();

    // Non-author tries to access edit page directly - should see Access Denied error
    await user2Page.goto(`/recipes/${recipeId}/update`);
    await expect(user2Page.getByText('Access Denied')).toBeVisible();
    await expect(user2Page.getByText('You can only edit your own recipes')).toBeVisible();

    // Author edits the recipe - modify all fields
    await user1Page.goto(`/recipes/${recipeId}/update`);
    await expect(user1Page.getByRole('heading', { name: 'Edit Recipe', level: 1 })).toBeVisible();

    const updatedRecipe = {
      title: `Updated Recipe ${runId}`,
      description: 'An updated **flour-based recipe** with new instructions.',
      source: 'Grandmas cookbook',
      prepTime: '25',
      cookTime: '45',
      calories: '550',
      ingredients: '- 2 cups flour\n- 1 cup milk\n- 2 eggs',
      instructions: '1. Mix ingredients\n2. Bake at 375F\n3. Cool and serve',
      tags: ['breakfast'],
    };

    await removeAllTags(user1Page, testRecipe.tags.length);
    await fillRecipeForm(user1Page, updatedRecipe);

    // Save changes
    await Promise.all([
      user1Page.waitForURL(`/recipes/${recipeId}`),
      user1Page.getByRole('button', { name: 'Update' }).click(),
    ]);

    // Verify all changes are persisted
    await expect(user1Page.getByRole('heading', { name: updatedRecipe.title, level: 1 })).toBeVisible();
    // Description is rendered as markdown in its own section
    await expect(user1Page.getByRole('heading', { name: 'Description', level: 2 })).toBeVisible();
    await expect(user1Page.getByText('flour-based recipe')).toBeVisible();
    // Source is plain text (not a URL), should be rendered as text
    await expect(user1Page.locator('.recipe-source').getByText('Grandmas cookbook')).toBeVisible();
    await expect(user1Page.locator('.recipe-meta').getByText(`${updatedRecipe.prepTime} min`)).toBeVisible();
    await expect(user1Page.locator('.recipe-meta').getByText(`${updatedRecipe.cookTime} min`)).toBeVisible();
    await expect(user1Page.locator('.recipe-meta .meta-item .meta-value').getByText(updatedRecipe.calories)).toBeVisible();
    await expect(user1Page.getByText('2 cups flour')).toBeVisible();
    await expect(user1Page.getByText('Mix ingredients')).toBeVisible();
    await expect(user1Page.locator('.tag').getByText(updatedRecipe.tags[0])).toBeVisible();
    // Old tags should not be present
    await expect(user1Page.locator('.tag').getByText('dinner')).not.toBeVisible();
    await expect(user1Page.locator('.tag').getByText('easy')).not.toBeVisible();
  });

  test('canceling edit discards all changes including tags', async ({ user1Page }) => {
    // Create a new recipe first
    const cancelTestRecipe = {
      title: `Cancel Test Recipe ${uniqueId()}`,
      description: 'A healthy **smoothie recipe** for breakfast.',
      source: 'Mom',
      prepTime: '5',
      cookTime: '10',
      calories: '200',
      ingredients: '- 1 banana\n- 1 cup yogurt',
      instructions: '1. Blend together\n2. Serve cold',
      tags: ['healthy', 'quick'],
    };

    await user1Page.goto('/recipes/create');
    await fillRecipeForm(user1Page, cancelTestRecipe);
    const cancelRecipeId = await submitNewRecipe(user1Page);

    // Go to edit page
    await Promise.all([
      user1Page.waitForURL(`/recipes/${cancelRecipeId}/update`),
      user1Page.getByRole('link', { name: 'Edit' }).click(),
    ]);

    // Make changes to all fields
    await removeAllTags(user1Page, cancelTestRecipe.tags.length);
    await fillRecipeForm(user1Page, {
      title: 'This Should Not Be Saved',
      description: 'Discarded description',
      source: 'Discarded source',
      prepTime: '99',
      cookTime: '88',
      calories: '9999',
      ingredients: '- Should not be saved',
      instructions: '1. This should not appear',
      tags: ['discarded-tag'],
    });

    // Cancel instead of saving
    await Promise.all([
      user1Page.waitForURL(`/recipes/${cancelRecipeId}`),
      user1Page.getByRole('link', { name: 'Cancel' }).click(),
    ]);

    // Verify original data is still intact
    await expect(user1Page.getByRole('heading', { name: cancelTestRecipe.title, level: 1 })).toBeVisible();
    // Description should still be the original (in its own section with h2 heading)
    await expect(user1Page.locator('.recipe-section').filter({ hasText: 'Description' }).getByText('smoothie recipe')).toBeVisible();
    // Source should still be the original
    await expect(user1Page.locator('.recipe-source').getByText('Mom')).toBeVisible();
    await expect(user1Page.locator('.recipe-meta').getByText(`${cancelTestRecipe.prepTime} min`)).toBeVisible();
    await expect(user1Page.locator('.recipe-meta').getByText(`${cancelTestRecipe.cookTime} min`)).toBeVisible();
    await expect(user1Page.locator('.recipe-meta .meta-item .meta-value').getByText(cancelTestRecipe.calories)).toBeVisible();
    await expect(user1Page.getByText('1 banana')).toBeVisible();
    await expect(user1Page.getByText('Blend together')).toBeVisible();
    
    // Original tags should still be present
    await expect(user1Page.locator('.tag').getByText('healthy')).toBeVisible();
    await expect(user1Page.locator('.tag').getByText('quick')).toBeVisible();
    
    // Discarded changes should NOT be present
    await expect(user1Page.getByText('This Should Not Be Saved')).not.toBeVisible();
    await expect(user1Page.getByText('Discarded description')).not.toBeVisible();
    await expect(user1Page.getByText('Discarded source')).not.toBeVisible();
    await expect(user1Page.getByText('99 min')).not.toBeVisible();
    await expect(user1Page.getByText('Should not be saved')).not.toBeVisible();
    await expect(user1Page.locator('.tag').getByText('discarded-tag')).not.toBeVisible();
  });
});
