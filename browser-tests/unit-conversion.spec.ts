import { createRecipe } from './api';
import { test, expect } from './fixtures';
import { uniqueId } from './unique-id';

test('visitors can add metric and imperial quantities, and the choice is remembered', async ({ page, user1Api }) => {
  const recipeId = await createRecipe(user1Api, {
    title: `Units ${uniqueId()}`,
    ingredients: '- 2 cups flour\n- 250 g butter',
    instructions: '1. Bake at 350°F',
  });
  await page.goto(`/recipes/${recipeId}`);
  const items = page.locator('#recipe-texts li');
  const metric = page.getByRole('button', { name: 'Metric' });
  const imperial = page.getByRole('button', { name: 'Imperial' });
  await expect(items).toHaveText(['2 cups flour', '250 g butter', 'Bake at 350°F']);

  await metric.click();
  await expect(items).toHaveText(['2 cups (240 g) flour', '250 g butter', 'Bake at 350°F (175 °C)']);
  await expect(metric).toHaveAttribute('aria-pressed', 'true');

  await imperial.click();
  const both = ['2 cups (240 g / 8.5 oz) flour', '250 g (8.8 oz) butter', 'Bake at 350°F (175 °C)'];
  await expect(items).toHaveText(both);

  await page.reload();
  await expect(items).toHaveText(both);

  await metric.click();
  await expect(items).toHaveText(['2 cups (8.5 oz) flour', '250 g (8.8 oz) butter', 'Bake at 350°F']);
});
