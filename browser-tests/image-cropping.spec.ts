import type { Page } from '@playwright/test';
import { test, expect } from './fixtures';
import { createRecipe } from './api';
import { fillRecipeForm, submitNewRecipe } from './recipe-form';
import { uniqueId } from './unique-id';

type Color = 'red' | 'lime' | 'blue';

/** A portrait PNG with a red, a green and a blue band, each as high as a 16:9 crop of the full width. */
async function createBandedImage(page: Page): Promise<Buffer> {
  const dataUrl = await page.evaluate(() => {
    const canvas = document.createElement('canvas');
    canvas.width = 800;
    canvas.height = 1350;
    const context = canvas.getContext('2d')!;
    ['red', 'lime', 'blue'].forEach((color, i) => {
      context.fillStyle = color;
      context.fillRect(0, i * 450, 800, 450);
    });
    return canvas.toDataURL('image/png');
  });
  return Buffer.from(dataUrl.split(',')[1], 'base64');
}

/** Returns the image size and the dominant color channel near the top, in the middle and near the bottom. */
async function describeImage(page: Page, selector: string) {
  return page.locator(selector).evaluate(async (img: HTMLImageElement) => {
    await img.decode();
    const canvas = document.createElement('canvas');
    canvas.width = img.naturalWidth;
    canvas.height = img.naturalHeight;
    const context = canvas.getContext('2d')!;
    context.drawImage(img, 0, 0);
    const colors = [0.1, 0.5, 0.9].map(y => {
      const pixel = context.getImageData(canvas.width / 2, Math.floor(canvas.height * y), 1, 1).data;
      return ['red', 'lime', 'blue'][[0, 1, 2].reduce((max, i) => (pixel[i] > pixel[max] ? i : max), 0)];
    });
    return { width: canvas.width, height: canvas.height, colors };
  });
}

const crop = (...colors: [Color, Color, Color]) => ({ width: 800, height: 450, colors });

async function selectionBox(page: Page) {
  return (await page.locator('cropper-selection').boundingBox())!;
}

async function chooseImage(page: Page) {
  const buffer = await createBandedImage(page);
  await page.locator('#image').setInputFiles({ name: 'bands.png', mimeType: 'image/png', buffer });
  await expect.poll(() => describeImage(page, '#preview-result')).toEqual(crop('lime', 'lime', 'lime'));
  await page.locator('cropper-canvas').scrollIntoViewIfNeeded();
}

/** Stays inside the viewport, because automated Firefox reports wrong positions outside of it. */
async function drag(page: Page, from: { x: number; y: number }, to: { x: number; y: number }) {
  const viewport = page.viewportSize()!;
  const clamp = (value: number, size: number) => Math.min(Math.max(value, 1), size - 1);
  await page.mouse.move(from.x, from.y);
  await page.mouse.down();
  await page.mouse.move(clamp(to.x, viewport.width), clamp(to.y, viewport.height), { steps: 3 });
  await page.mouse.up();
}

async function dragSelection(page: Page, deltaY: number) {
  const box = await selectionBox(page);
  const center = { x: box.x + box.width / 2, y: box.y + box.height / 2 };
  await drag(page, center, { x: center.x, y: center.y + deltaY });
}

test.describe('Image cropping', () => {
  test('saves the selected part of an uploaded image', async ({ user1Page: page }) => {
    await page.goto('/recipes/create');
    await fillRecipeForm(page, {
      title: `Cropped ${uniqueId()}`,
      ingredients: '- 1 cup rice',
      instructions: '1. Cook rice',
    });
    await chooseImage(page);

    await dragSelection(page, -2 * (await selectionBox(page)).height);
    await expect.poll(() => describeImage(page, '#preview-result')).toEqual(crop('red', 'red', 'red'));

    const recipeId = await submitNewRecipe(page);
    await page.goto(`/recipes/${recipeId}/update`);
    expect(await describeImage(page, '#current-image')).toEqual(crop('red', 'red', 'red'));
  });

  test('zooms, resets and keeps the selection inside the image', async ({ user1Page: page }) => {
    await page.goto('/recipes/create');
    await chooseImage(page);
    const canvas = (await page.locator('cropper-canvas').boundingBox())!;
    const image = page.locator('cropper-image');

    await page.locator('#zoom-in').click();
    await expect.poll(async () => (await image.boundingBox())!.width).toBeGreaterThan(canvas.width * 1.05);

    for (let i = 0; i < 3; i++) {
      await page.locator('#zoom-out').click();
    }
    await expect.poll(async () => (await image.boundingBox())!.width).toBeCloseTo(canvas.width, 0);

    await page.locator('cropper-canvas').scrollIntoViewIfNeeded();
    const { height } = await selectionBox(page);
    await dragSelection(page, height * 0.7);
    await expect.poll(() => describeImage(page, '#preview-result')).toEqual(crop('lime', 'blue', 'blue'));
    await dragSelection(page, height * 2);
    await expect.poll(() => describeImage(page, '#preview-result')).toEqual(crop('blue', 'blue', 'blue'));

    // Shrinks the selection from its top left corner, then drags the corner far outside of the image.
    const { x, y, width } = await selectionBox(page);
    const inner = { x: x + width * 0.4, y: y + height * 0.4 };
    await drag(page, { x: x + 2, y: y + 2 }, inner);
    await expect.poll(async () => (await selectionBox(page)).width).toBeLessThan(width * 0.7);
    await drag(page, inner, { x: x - 60, y: y - 60 });
    const box = await selectionBox(page);
    expect(box.x).toBeCloseTo(x, 0);
    expect(box.width / box.height).toBeCloseTo(16 / 9, 1);

    await page.locator('#reset-crop').click();
    await expect.poll(() => describeImage(page, '#preview-result')).toEqual(crop('lime', 'lime', 'lime'));
  });

  test('crops the existing image of a recipe', async ({ user1Api, user1Page: page }) => {
    const recipeId = await createRecipe(user1Api, { title: `Crop Existing ${uniqueId()}` });
    await page.goto(`/recipes/${recipeId}/update`);
    await chooseImage(page);
    await dragSelection(page, (await selectionBox(page)).height * 0.7);
    await expect.poll(() => describeImage(page, '#preview-result')).toEqual(crop('lime', 'blue', 'blue'));
    const save = () =>
      Promise.all([page.waitForURL(`/recipes/${recipeId}`), page.getByRole('button', { name: 'Update' }).click()]);
    await save();

    await page.goto(`/recipes/${recipeId}/update`);
    await page.locator('#crop-existing-btn').click();
    await expect.poll(() => describeImage(page, '#preview-result')).toEqual(crop('lime', 'blue', 'blue'));
    await page.locator('cropper-canvas').scrollIntoViewIfNeeded();
    // Shrinks the selection from the top, so that only the lower part is left.
    const box = await selectionBox(page);
    await drag(page, { x: box.x + 2, y: box.y + 2 }, { x: box.x + box.width * 0.6, y: box.y + box.height * 0.6 });
    await expect.poll(() => describeImage(page, '#preview-result')).toEqual(crop('blue', 'blue', 'blue'));
    await save();

    await page.goto(`/recipes/${recipeId}/update`);
    expect(await describeImage(page, '#current-image')).toEqual(crop('blue', 'blue', 'blue'));
  });
});
