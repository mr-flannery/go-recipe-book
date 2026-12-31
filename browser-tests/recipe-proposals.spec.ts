import { createRecipe } from './api';
import { expect, test } from './fixtures';
import { fillRecipeForm } from './recipe-form';
import { uniqueId } from './unique-id';

test('author adjusts and accepts proposed changes', async ({ user1Api, user1Page, user2Page }) => {
  const title = `Rice ${uniqueId()}`;
  const recipeId = await createRecipe(user1Api, { title, ingredients: '- 1 cup rice\n- salt', tags: ['quick'] });

  await user2Page.goto(`/recipes/${recipeId}`);
  await user2Page.getByRole('link', { name: 'Propose changes' }).click();
  await fillRecipeForm(user2Page, { title, ingredients: '- 2 cups rice\n- salt', tags: ['vegan'] });
  await user2Page.getByLabel('Message to the author').fill('One cup is not enough');
  await user2Page.getByRole('button', { name: 'Submit proposal' }).click();
  await user2Page.waitForURL(/\/proposals\/\d+$/);
  await expect(user2Page.locator('del')).toHaveText(['- 1 cup rice']);
  await expect(user2Page.locator('ins')).toHaveText(['vegan', '- 2 cups rice']);

  await user1Page.goto('/proposals');
  await expect(user1Page.getByRole('link', { name: /^Proposals \(\d+\)$/ })).toBeVisible();
  await user1Page.getByRole('link', { name: title }).click();
  await expect(user1Page.getByText('One cup is not enough')).toBeVisible();
  await user1Page.getByRole('link', { name: 'Review and accept' }).click();
  await fillRecipeForm(user1Page, { title: `${title} deluxe` });
  await user1Page.getByRole('button', { name: 'Accept' }).click();
  await user1Page.waitForURL(`/recipes/${recipeId}`);
  await expect(user1Page.getByRole('heading', { name: `${title} deluxe` })).toBeVisible();
  await expect(user1Page.getByText('2 cups rice')).toBeVisible();
  await expect(user1Page.locator('.tag-author', { hasText: 'vegan' })).toBeVisible();

  await user2Page.reload();
  await expect(user2Page.getByText('accepted', { exact: true })).toBeVisible();
});

test('author rejects proposed changes with a message', async ({ user1Api, user1Page, user2Page }) => {
  const title = `Rice ${uniqueId()}`;
  const recipeId = await createRecipe(user1Api, { title });

  await user2Page.goto(`/recipes/${recipeId}/propose`);
  await fillRecipeForm(user2Page, { title: `${title} with peas` });
  await user2Page.getByRole('button', { name: 'Submit proposal' }).click();
  await user2Page.waitForURL(/\/proposals\/\d+$/);

  await user1Page.goto(user2Page.url());
  await user1Page.getByLabel('Message to the proposer').fill('No peas, please');
  await user1Page.getByRole('button', { name: 'Reject' }).click();
  await expect(user1Page.getByText('rejected', { exact: true })).toBeVisible();

  await user2Page.reload();
  await expect(user2Page.getByText('No peas, please')).toBeVisible();
  await user2Page.goto(`/recipes/${recipeId}`);
  await expect(user2Page.getByRole('heading', { name: title, exact: true })).toBeVisible();
});

test('proposer has one open proposal at a time and can withdraw it', async ({ user1Api, user2Page }) => {
  const title = `Rice ${uniqueId()}`;
  const recipeId = await createRecipe(user1Api, { title });

  await user2Page.goto(`/recipes/${recipeId}/propose`);
  await user2Page.getByRole('button', { name: 'Submit proposal' }).click();
  await expect(user2Page.getByText("You haven't changed anything yet.")).toBeVisible();
  await fillRecipeForm(user2Page, { title: `${title} with peas` });
  await user2Page.getByRole('button', { name: 'Submit proposal' }).click();
  await user2Page.waitForURL(/\/proposals\/\d+$/);
  const proposalUrl = user2Page.url();

  await user2Page.goto(`/recipes/${recipeId}`);
  await expect(user2Page.getByRole('link', { name: 'Propose changes' })).toHaveCount(0);
  await user2Page.getByRole('link', { name: 'View your proposal' }).click();
  await user2Page.waitForURL(proposalUrl);
  await user2Page.goto(`/recipes/${recipeId}/propose`);
  await user2Page.waitForURL(proposalUrl);

  await user2Page.getByRole('button', { name: 'Withdraw proposal' }).click();
  await expect(user2Page.getByText('withdrawn', { exact: true })).toBeVisible();
  await expect(user2Page.getByRole('button', { name: 'Withdraw proposal' })).toHaveCount(0);

  await user2Page.goto(`/recipes/${recipeId}`);
  await user2Page.getByRole('link', { name: 'Propose changes' }).click();
  await user2Page.waitForURL(`/recipes/${recipeId}/propose`);
});
