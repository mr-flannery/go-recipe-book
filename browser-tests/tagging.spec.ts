import { createRecipe } from './api';
import { test, expect } from './fixtures';
import { fillRecipeForm, openLiveTagInput, submitNewRecipe } from './recipe-form';
import { uniqueId } from './unique-id';

test.describe.serial('Tagging', () => {
  test.describe('Author Tags', () => {
    test('author can add tags on recipe creation and they persist', async ({ user1Page }) => {
      const testRecipe = {
        title: `Tag Test Recipe ${uniqueId()}`,
        prepTime: '10',
        cookTime: '20',
        calories: '300',
        ingredients: '- 1 cup rice',
        instructions: '1. Cook rice',
        tags: ['vegetarian', 'easy'],
      };

      await user1Page.goto('/recipes/create');

      await fillRecipeForm(user1Page, testRecipe);

      await expect(user1Page.locator('#tags-container .tag')).toHaveCount(2);
      await expect(user1Page.locator('#tags-container .tag').getByText('vegetarian')).toBeVisible();
      await expect(user1Page.locator('#tags-container .tag').getByText('easy')).toBeVisible();

      await submitNewRecipe(user1Page);

      await expect(user1Page.locator('#author-tags-container .tag').getByText('vegetarian')).toBeVisible();
      await expect(user1Page.locator('#author-tags-container .tag').getByText('easy')).toBeVisible();
    });

    test('author can add and remove tags via live editing on view page', async ({ user1Api, user1Page }) => {
      const recipeId = await createRecipe(user1Api, { title: `Live Tag Edit Recipe ${uniqueId()}`, tags: ['healthy'] });
      const recipeUrl = `/recipes/${recipeId}`;
      await user1Page.goto(recipeUrl);

      await expect(user1Page.locator('#author-tags-container .tag').getByText('healthy')).toBeVisible();
      await openLiveTagInput(user1Page, 'author-tags');
      await expect(user1Page.locator('#author-tags-input')).toBeVisible();

      await user1Page.locator('#author-tags-input').fill('snack');
      await user1Page.locator('#author-tags-input').press('Enter');

      await user1Page.waitForURL(recipeUrl);
      await expect(user1Page.locator('#author-tags-container .tag').getByText('snack')).toBeVisible();

      await expect(user1Page.locator('#author-tags-container .tag').getByText('healthy')).toBeVisible();
      const healthyTag = user1Page.locator('#author-tags-container .tag').filter({ hasText: 'healthy' });
      await healthyTag.locator('.tag-remove').click();

      await user1Page.waitForURL(recipeUrl);
      await expect(user1Page.locator('#author-tags-container .tag').getByText('healthy')).not.toBeVisible();
      await expect(user1Page.locator('#author-tags-container .tag').getByText('snack')).toBeVisible();
    });

    test('non-author cannot edit author tags on view page', async ({ user1Api, user1Page, user2Page }) => {
      const recipeId = await createRecipe(user1Api, { title: `Non-Author Tag Test ${uniqueId()}`, tags: ['fruit'] });
      const recipeUrl = `/recipes/${recipeId}`;
      await user1Page.goto(recipeUrl);

      await openLiveTagInput(user1Page, 'author-tags');
      await expect(user1Page.locator('#author-tags-input')).toBeVisible();
      await expect(user1Page.locator('#author-tags-container .tag-remove')).toBeVisible();

      await user2Page.goto(recipeUrl);

      await expect(user2Page.locator('#author-tags-container .tag').getByText('fruit')).toBeVisible();
      await expect(user2Page.locator('#author-tags-input')).not.toBeVisible();
      await expect(user2Page.locator('#author-tags-container .tag-remove')).not.toBeVisible();
    });
  });

  test.describe('User Tags', () => {
    test('logged-in user can add and remove personal tags on view page', async ({ user1Api, user1Page }) => {
      const recipeId = await createRecipe(user1Api, { title: `User Tag Test Recipe ${uniqueId()}` });
      const recipeUrl = `/recipes/${recipeId}`;
      await user1Page.goto(recipeUrl);

      await openLiveTagInput(user1Page, 'user-tags');
      await expect(user1Page.locator('#user-tags-input')).toBeVisible();

      await user1Page.locator('#user-tags-input').fill('favorite');
      await user1Page.locator('#user-tags-input').press('Enter');

      await user1Page.waitForURL(recipeUrl);
      await expect(user1Page.locator('#user-tags-container .tag').getByText('favorite')).toBeVisible();

      await openLiveTagInput(user1Page, 'user-tags');
      await user1Page.locator('#user-tags-input').fill('try-later');
      await user1Page.locator('#user-tags-input').press('Enter');

      await user1Page.waitForURL(recipeUrl);
      await expect(user1Page.locator('#user-tags-container .tag').getByText('try-later')).toBeVisible();

      const favoriteTag = user1Page.locator('#user-tags-container .tag').filter({ hasText: 'favorite' });
      await favoriteTag.locator('.tag-remove').click();

      await user1Page.waitForURL(recipeUrl);
      await expect(user1Page.locator('#user-tags-container .tag').getByText('favorite')).not.toBeVisible();
      await expect(user1Page.locator('#user-tags-container .tag').getByText('try-later')).toBeVisible();
    });

    test('user tags are individual per user', async ({ user1Api, user1Page, user2Page }) => {
      const recipeId = await createRecipe(user1Api, { title: `Individual User Tags Test ${uniqueId()}` });
      const recipeUrl = `/recipes/${recipeId}`;
      await user1Page.goto(recipeUrl);

      await openLiveTagInput(user1Page, 'user-tags');
      await user1Page.locator('#user-tags-input').fill('user1-personal');
      await user1Page.locator('#user-tags-input').press('Enter');

      await user1Page.waitForURL(recipeUrl);
      await expect(user1Page.locator('#user-tags-container .tag').getByText('user1-personal')).toBeVisible();

      await user2Page.goto(recipeUrl);
      await expect(user2Page.locator('#user-tags-container .tag').getByText('user1-personal')).not.toBeVisible();

      await openLiveTagInput(user2Page, 'user-tags');
      await user2Page.locator('#user-tags-input').fill('user2-personal');
      await user2Page.locator('#user-tags-input').press('Enter');

      await user2Page.waitForURL(recipeUrl);
      await expect(user2Page.locator('#user-tags-container .tag').getByText('user2-personal')).toBeVisible();
      await expect(user2Page.locator('#user-tags-container .tag').getByText('user1-personal')).not.toBeVisible();

      await user1Page.reload();
      await expect(user1Page.locator('#user-tags-container .tag').getByText('user1-personal')).toBeVisible();
      await expect(user1Page.locator('#user-tags-container .tag').getByText('user2-personal')).not.toBeVisible();
    });
  });

  test.describe('Tag Editing on Create/Update Pages', () => {
    test('author can modify tags on update page and changes persist', async ({ user1Api, user1Page }) => {
      const recipeId = await createRecipe(user1Api, { title: `Update Tags Test ${uniqueId()}`, tags: ['tropical', 'sweet'] });
      const recipeUrl = `/recipes/${recipeId}`;
      await user1Page.goto(recipeUrl);

      await Promise.all([
        user1Page.waitForURL(`/recipes/${recipeId}/update`),
        user1Page.getByRole('link', { name: 'Edit' }).click(),
      ]);

      await expect(user1Page.locator('#tags-container .tag').getByText('tropical')).toBeVisible();
      await expect(user1Page.locator('#tags-container .tag').getByText('sweet')).toBeVisible();

      const tropicalTag = user1Page.locator('#tags-container .tag').filter({ hasText: 'tropical' });
      await tropicalTag.locator('.tag-remove').click();

      await user1Page.locator('#tags-input').fill('dessert');
      await user1Page.locator('#tags-input').press('Enter');

      await expect(user1Page.locator('#tags-container .tag').getByText('tropical')).not.toBeVisible();
      await expect(user1Page.locator('#tags-container .tag').getByText('sweet')).toBeVisible();
      await expect(user1Page.locator('#tags-container .tag').getByText('dessert')).toBeVisible();

      await Promise.all([
        user1Page.waitForURL(recipeUrl),
        user1Page.getByRole('button', { name: 'Update' }).click(),
      ]);

      await expect(user1Page.locator('#author-tags-container .tag').getByText('tropical')).not.toBeVisible();
      await expect(user1Page.locator('#author-tags-container .tag').getByText('sweet')).toBeVisible();
      await expect(user1Page.locator('#author-tags-container .tag').getByText('dessert')).toBeVisible();
    });
  });
});
