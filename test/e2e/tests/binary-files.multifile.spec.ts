import { test, expect } from '@playwright/test';
import { clearAllComments, loadPage, revealFile, fileHeader, submitFileLevelComment } from './helpers';

// Images and other binary files show their contents (or sizes) from
// /api/file/blob instead of a diff, and take file-level comments.

const IMAGE = 'dot.png';

test.describe('Binary files — images', () => {
  test.beforeEach(async ({ page, request }) => {
    await clearAllComments(request);
    await loadPage(page);
  });

  test('an image shows the picture with its dimensions and size instead of a diff', async ({ page }) => {
    const item = await revealFile(page, IMAGE);
    const side = item.locator('.crit-blob-side');
    await expect(side).toHaveCount(1);
    await expect(side.locator('.crit-blob-label')).toHaveText('After');
    await expect(side.locator('.crit-blob-meta')).toHaveText(/^1 × 1 · \d+ B$/);
    await expect(side.locator('.crit-blob-image')).toBeVisible();
  });

  test('a file-level comment keeps the loaded image in place', async ({ page }) => {
    const item = await revealFile(page, IMAGE);
    const image = item.locator('.crit-blob-image');
    await expect(image).toBeVisible();
    await image.evaluate(el => el.setAttribute('data-e2e-loaded', ''));

    await submitFileLevelComment(page, {
      header: fileHeader(page, IMAGE),
      scope: item,
      content: item.locator('.crit-blob-view'),
      body: 'Make the dot bigger',
    });
    await expect(item.locator('.crit-blob-image[data-e2e-loaded]')).toHaveCount(1);
  });
});
