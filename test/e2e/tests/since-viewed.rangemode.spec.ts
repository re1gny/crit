import { test, expect } from '@playwright/test';
import { createHash } from 'crypto';
import { clearAllComments, diffLine, fileHeader, loadPage, revealFile } from './helpers';
import { ensureRangeFocus } from './range-helpers';

test.describe('Since viewed — Range Mode', () => {
  test.beforeEach(async ({ request }) => {
    await clearAllComments(request);
    await ensureRangeFocus(request);
  });

  test('a file that changed after it was viewed opens on the new edits', async ({ page, request }) => {
    // The range is pinned to its commits, so an older viewed version comes
    // from the API rather than from an edit on disk.
    const viewedText = 'older\n';
    const put = await request.put('/api/viewed', {
      data: { files: [{
        path: 'b.txt', viewed: true, content: viewedText,
        file_hash: 'sha256:' + createHash('sha256').update(viewedText).digest('hex'),
      }] },
    });
    expect(put.status()).toBe(204);

    await loadPage(page);
    const item = await revealFile(page, 'b.txt');
    const toggle = fileHeader(page, 'b.txt').locator('.file-header-toggle');
    await expect(toggle.getByRole('button', { name: 'Since viewed' })).toHaveAttribute('aria-pressed', 'true');
    await expect(diffLine(item, 1, 'old')).toHaveText('older');
    await expect(diffLine(item, 1)).toHaveText('beta');

    await toggle.getByRole('button', { name: 'Full diff' }).click();
    await expect(diffLine(item, 1)).toHaveText('beta');
    await expect(diffLine(item, 1, 'old')).toHaveCount(0);
  });
});
