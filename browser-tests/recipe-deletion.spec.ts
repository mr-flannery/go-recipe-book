import { createRecipe } from './api';
import { test, expect } from './fixtures';
import { expectRecipeTitles, openRecipeList } from './recipe-list';
import { uniqueId } from './unique-id';

test.describe.serial('Recipe Deletion', () => {
  test('author can delete recipe and non-author cannot', async ({ user1Api, user1Page, user2Page }) => {
    const runId = uniqueId();
    const title = `Delete Test Recipe ${runId}`;
    const recipeId = await createRecipe(user1Api, { title });
    await user1Page.goto(`/recipes/${recipeId}`);

    // Verify author sees Delete button
    await expect(user1Page.getByRole('button', { name: 'Delete' })).toBeVisible();

    // Non-author (user2) views the same recipe - should NOT see Delete button
    await user2Page.goto(`/recipes/${recipeId}`);
    await expect(user2Page.getByRole('heading', { name: title, level: 1 })).toBeVisible();
    await expect(user2Page.getByRole('button', { name: 'Delete' })).not.toBeVisible();

    // Non-author tries to delete via API directly - should be forbidden
    const deleteResponse = await user2Page.request.delete(`/recipes/${recipeId}/delete`);
    expect(deleteResponse.status()).toBe(403);
    const responseText = await deleteResponse.text();
    expect(responseText).toContain('Forbidden');

    // Verify recipe still exists after failed delete attempt
    await user2Page.reload();
    await expect(user2Page.getByRole('heading', { name: title, level: 1 })).toBeVisible();

    // Author deletes the recipe
    user1Page.on('dialog', dialog => dialog.accept());
    await Promise.all([
      user1Page.waitForURL('/recipes'),
      user1Page.getByRole('button', { name: 'Delete' }).click(),
    ]);

    // Verify recipe is no longer on the overview page
    await openRecipeList(user1Page, runId);
    await expectRecipeTitles(user1Page, []);

    // Verify recipe is not accessible anymore
    const viewResponse = await user1Page.goto(`/recipes/${recipeId}`);
    expect(viewResponse?.status()).toBe(404);
  });
});
