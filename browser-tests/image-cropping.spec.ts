import type { Page } from '@playwright/test';
import { test, expect } from './fixtures';
import { createRecipe } from './api';
import { fillRecipeForm, submitNewRecipe } from './recipe-form';
import { uniqueId } from './unique-id';

type Color = 'red' | 'lime' | 'blue';

interface BandedImage {
  width: number;
  height: number;
  bands: 'rows' | 'columns';
}

/** Each band is as high as a 16:9 crop of the full width. */
const PORTRAIT: BandedImage = { width: 800, height: 1350, bands: 'rows' };

/** A PNG with a red, a green and a blue band of equal size. */
async function createBandedImage(page: Page, image: BandedImage): Promise<Buffer> {
  const dataUrl = await page.evaluate(({ width, height, bands }) => {
    const canvas = document.createElement('canvas');
    canvas.width = width;
    canvas.height = height;
    const context = canvas.getContext('2d')!;
    ['red', 'lime', 'blue'].forEach((color, i) => {
      context.fillStyle = color;
      if (bands === 'rows') {
        context.fillRect(0, (i * height) / 3, width, height / 3);
      } else {
        context.fillRect((i * width) / 3, 0, width / 3, height);
      }
    });
    return canvas.toDataURL('image/png');
  }, image);
  return Buffer.from(dataUrl.split(',')[1], 'base64');
}

/** Returns the image size and the dominant color channel near the top left, in the middle and near the bottom right. */
async function describeImage(page: Page, selector: string) {
  return page.locator(selector).evaluate(async (img: HTMLImageElement) => {
    await img.decode();
    const canvas = document.createElement('canvas');
    canvas.width = img.naturalWidth;
    canvas.height = img.naturalHeight;
    const context = canvas.getContext('2d')!;
    context.drawImage(img, 0, 0);
    const colors = [0.1, 0.5, 0.9].map(position => {
      const pixel = context.getImageData(Math.floor(canvas.width * position), Math.floor(canvas.height * position), 1, 1).data;
      return ['red', 'lime', 'blue'][[0, 1, 2].reduce((max, i) => (pixel[i] > pixel[max] ? i : max), 0)];
    });
    return { width: canvas.width, height: canvas.height, colors };
  });
}

const crop = (...colors: [Color, Color, Color]) => ({ width: 800, height: 450, colors });

async function selectionBox(page: Page) {
  return (await page.locator('cropper-selection').boundingBox())!;
}

async function chooseImage(page: Page, image = PORTRAIT, expected = crop('lime', 'lime', 'lime')) {
  const buffer = await createBandedImage(page, image);
  await page.locator('#image').setInputFiles({ name: 'bands.png', mimeType: 'image/png', buffer });
  await expect.poll(() => describeImage(page, '#preview-result')).toEqual(expected);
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

async function dragSelection(page: Page, deltaY: number, deltaX = 0) {
  const box = await selectionBox(page);
  const center = { x: box.x + box.width / 2, y: box.y + box.height / 2 };
  await drag(page, center, { x: center.x + deltaX, y: center.y + deltaY });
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

  const zoomedImages: { name: string; image: BandedImage }[] = [
    { name: '16:9 image vertically', image: { width: 1600, height: 900, bands: 'rows' } },
    { name: '16:9 image horizontally', image: { width: 1600, height: 900, bands: 'columns' } },
    { name: 'portrait image horizontally', image: { ...PORTRAIT, bands: 'columns' } },
  ];
  for (const { name, image } of zoomedImages) {
    test(`reaches every part of a zoomed ${name}`, async ({ user1Page: page }) => {
      await page.goto('/recipes/create');
      await chooseImage(page, image, crop('red', 'lime', 'blue'));
      for (let i = 0; i < 5; i++) {
        await page.locator('#zoom-in').click();
      }
      await page.locator('cropper-canvas').scrollIntoViewIfNeeded();

      const { width, height } = await selectionBox(page);
      // Each drag starts in the center and may be cut short by the viewport, so it takes several to get across.
      const dragFar = async (direction: 1 | -1) => {
        for (let i = 0; i < 3; i++) {
          await (image.bands === 'rows'
            ? dragSelection(page, direction * height)
            : dragSelection(page, 0, direction * width));
        }
      };

      await dragFar(1);
      await expect.poll(() => describeImage(page, '#preview-result')).toEqual(crop('lime', 'blue', 'blue'));
      await dragFar(-1);
      await expect.poll(() => describeImage(page, '#preview-result')).toEqual(crop('red', 'red', 'lime'));
    });
  }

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

  test('rejects files that are not images and keeps the entered values', async ({ user1Page: page }) => {
    await page.goto('/recipes/create');
    const title = `Not An Image ${uniqueId()}`;
    await fillRecipeForm(page, { title, ingredients: '- 1 cup rice', instructions: '1. Cook rice' });
    await page.locator('#image').setInputFiles({ name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from('not an image') });
    await page.locator('button[type="submit"][form="recipe-form"]').click();
    await expect(page.locator('.error')).toContainText('The image must be a JPEG');
    await expect(page.locator('#title')).toHaveValue(title);
  });

  test('removes the image of a recipe unless a new one is chosen', async ({ user1Api, user1Page: page }) => {
    const recipeId = await createRecipe(user1Api, { title: `Remove Image ${uniqueId()}` });
    const edit = () => page.goto(`/recipes/${recipeId}/update`);
    const save = () =>
      Promise.all([page.waitForURL(`/recipes/${recipeId}`), page.getByRole('button', { name: 'Update' }).click()]);
    await edit();
    await chooseImage(page);
    await save();

    await edit();
    await page.getByLabel('Remove image').check();
    await chooseImage(page);
    await save();
    await edit();
    await expect(page.locator('#current-image')).toBeVisible();

    await page.getByLabel('Remove image').check();
    await save();
    await edit();
    await expect(page.locator('#current-image-container')).toHaveText('No current image');
  });
});
