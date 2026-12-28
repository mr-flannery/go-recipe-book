import { createRecipe } from './api';
import { test, expect } from './fixtures';
import { openLiveTagInput } from './recipe-form';
import { uniqueId } from './unique-id';

test.describe.serial('Tag Input UX', () => {
  // Six existing tags share this prefix, so searching for it always lists them plus the 'Create' entry.
  let tagPrefix: string;
  let recipeId: string;
  const suggestionCount = 7;

  test.beforeAll(async ({ user1Api }) => {
    tagPrefix = uniqueId();
    recipeId = await createRecipe(user1Api, {
      title: `Tag Suggestions Recipe ${tagPrefix}`,
      tags: [1, 2, 3, 4, 5, 6].map(n => `${tagPrefix}-${n}`),
    });
  });

  test.describe('Suggestions Visibility', () => {
    test('no suggestions shown on empty focus', async ({ user1Page }) => {
      await user1Page.goto('/recipes/create');
      
      const input = user1Page.locator('#tags-input');
      const suggestions = user1Page.locator('#tags-suggestions');
      
      const searchedTerms: (string | null)[] = [];
      user1Page.on('request', request => {
        const url = new URL(request.url());
        if (url.pathname === '/api/tags/search') {
          searchedTerms.push(url.searchParams.get('q'));
        }
      });

      await input.focus();
      await expect(input).toBeFocused();
      await expect(suggestions).not.toBeVisible();

      // Suggestions load asynchronously, so also check that only typing triggered a search.
      await input.fill('a');
      await expect(suggestions).toBeVisible();
      expect(searchedTerms).toEqual(['a']);
    });

    test('suggestions hidden when input cleared', async ({ user1Page }) => {
      await user1Page.goto('/recipes/create');
      
      const input = user1Page.locator('#tags-input');
      const suggestions = user1Page.locator('#tags-suggestions');
      
      await input.fill('test');
      await expect(suggestions).toBeVisible();
      
      await input.fill('');
      await expect(suggestions).not.toBeVisible();
    });

    test('suggestions appear when typing', async ({ user1Page }) => {
      await user1Page.goto('/recipes/create');
      
      const input = user1Page.locator('#tags-input');
      const suggestions = user1Page.locator('#tags-suggestions');
      
      await input.fill('a');
      await expect(suggestions).toBeVisible();
    });
  });

  test.describe('Keyboard Navigation', () => {
    test('arrow down highlights first suggestion', async ({ user1Page }) => {
      await user1Page.goto('/recipes/create');
      
      const input = user1Page.locator('#tags-input');
      const suggestions = user1Page.locator('#tags-suggestions');
      
      await input.fill('test');
      await expect(suggestions).toBeVisible();
      
      await input.press('ArrowDown');
      
      const firstSuggestion = suggestions.locator('.tag-suggestion').first();
      await expect(firstSuggestion).toHaveClass(/selected/);
    });

    test('arrow up and down cycle through suggestions', async ({ user1Page }) => {
      await user1Page.goto('/recipes/create');

      const input = user1Page.locator('#tags-input');
      const suggestions = user1Page.locator('#tags-suggestions .tag-suggestion');

      await input.fill(tagPrefix);
      await expect(suggestions).toHaveCount(suggestionCount);

      await input.press('ArrowDown');
      await expect(suggestions.nth(0)).toHaveClass(/selected/);

      await input.press('ArrowDown');
      await expect(suggestions.nth(1)).toHaveClass(/selected/);
      await expect(suggestions.nth(0)).not.toHaveClass(/selected/);

      await input.press('ArrowUp');
      await expect(suggestions.nth(0)).toHaveClass(/selected/);
      await expect(suggestions.nth(1)).not.toHaveClass(/selected/);
    });

    test('selected suggestion scrolls into view', async ({ user1Page }) => {
      await user1Page.goto(`/recipes/${recipeId}`);

      await openLiveTagInput(user1Page, 'author-tags');
      const input = user1Page.locator('#author-tags-input');
      const suggestions = user1Page.locator('#author-tags-suggestions .tag-suggestion');

      await input.fill(tagPrefix);
      await expect(suggestions).toHaveCount(suggestionCount);
      await expect(suggestions.last()).not.toBeInViewport();

      for (let i = 0; i < suggestionCount; i++) {
        await input.press('ArrowDown');
      }

      await expect(suggestions.last()).toHaveClass(/selected/);
      await expect(suggestions.last()).toBeInViewport();
    });

    test('escape clears input and hides suggestions', async ({ user1Page }) => {
      await user1Page.goto('/recipes/create');
      
      const input = user1Page.locator('#tags-input');
      const suggestions = user1Page.locator('#tags-suggestions');
      
      await input.fill('test');
      await expect(suggestions).toBeVisible();
      await expect(input).toHaveValue('test');
      
      await input.press('Escape');
      
      await expect(suggestions).not.toBeVisible();
      await expect(input).toHaveValue('');
    });

    test('enter selects highlighted suggestion', async ({ user1Page }) => {
      await user1Page.goto('/recipes/create');
      
      const input = user1Page.locator('#tags-input');
      const suggestions = user1Page.locator('#tags-suggestions');
      const tagsContainer = user1Page.locator('#tags-container');
      
      await input.fill(tagPrefix);
      await expect(suggestions).toBeVisible();
      
      await input.press('ArrowDown');
      await expect(suggestions.locator('.tag-suggestion.selected')).toHaveText(`${tagPrefix}-1`);
      
      await input.press('Enter');
      
      await expect(suggestions).not.toBeVisible();
      await expect(input).toHaveValue('');
      await expect(tagsContainer.locator('.tag')).toContainText(`${tagPrefix}-1`);
    });
  });

  test.describe('Overlay Behavior', () => {
    test('suggestions overlay uses absolute positioning', async ({ user1Page }) => {
      await user1Page.goto('/recipes/create');
      
      const input = user1Page.locator('#tags-input');
      const suggestions = user1Page.locator('#tags-suggestions');
      
      await input.fill('test');
      await expect(suggestions).toBeVisible();
      
      const position = await suggestions.evaluate((el) => {
        return window.getComputedStyle(el).position;
      });
      
      expect(position).toBe('absolute');
    });
  });

  test.describe('Tag Names Containing HTML', () => {
    test('are shown as text in suggestions and selected tags', async ({ user1Api, user2Page }) => {
      const tag = `<img src="x">${uniqueId().slice(-8)}`;
      await createRecipe(user1Api, { title: `HTML Tag Recipe ${uniqueId()}`, tags: [tag] });
      await user2Page.goto('/recipes/create');

      const input = user2Page.locator('#tags-input');
      const suggestions = user2Page.locator('#tags-suggestions');
      const tagsContainer = user2Page.locator('#tags-container');

      await input.fill(tag);
      await expect(suggestions.locator('.tag-suggestion').first()).toHaveText(tag);
      await expect(suggestions.locator('img')).toHaveCount(0);

      await suggestions.locator('.tag-suggestion').first().click();
      await expect(tagsContainer.locator('.tag')).toContainText(tag);
      await expect(tagsContainer.locator('.tag img')).toHaveCount(0);

      await tagsContainer.locator('.tag-remove').click();
      await expect(tagsContainer.locator('.tag')).toHaveCount(0);
    });
  });

  test.describe('Remove Button', () => {
    test('clicking remove button deletes tag', async ({ user1Page }) => {
      await user1Page.goto('/recipes/create');
      
      const input = user1Page.locator('#tags-input');
      const tagsContainer = user1Page.locator('#tags-container');
      
      await input.fill('removeme');
      await input.press('Enter');
      
      await expect(tagsContainer.locator('.tag')).toHaveCount(1);
      await expect(tagsContainer.locator('.tag')).toContainText('removeme');
      
      await tagsContainer.locator('.tag-remove').click();
      
      await expect(tagsContainer.locator('.tag')).toHaveCount(0);
    });

    test('remove button has pointer cursor', async ({ user1Page }) => {
      await user1Page.goto('/recipes/create');
      
      const input = user1Page.locator('#tags-input');
      const tagsContainer = user1Page.locator('#tags-container');
      
      await input.fill('cursortest');
      await input.press('Enter');
      
      const removeButton = tagsContainer.locator('.tag-remove');
      await expect(removeButton).toBeVisible();
      
      const cursor = await removeButton.evaluate((el) => {
        return window.getComputedStyle(el).cursor;
      });
      
      expect(cursor).toBe('pointer');
    });
  });
});
