import { test, expect, type APIRequestContext, type Page } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';
import { clearAllComments, diffLine, fileHeader, loadPage, revealFile, roundComplete, sessionCwd } from './helpers';

test.describe('Since viewed — File Mode', () => {
  const originals = new Map<string, string>();

  async function edit(request: APIRequestContext, file: string, change: (text: string) => string) {
    const filePath = path.join(await sessionCwd(request), file);
    const text = fs.readFileSync(filePath, 'utf8');
    if (!originals.has(filePath)) originals.set(filePath, text);
    const changed = change(text);
    expect(changed).not.toBe(text);
    fs.writeFileSync(filePath, changed);
    await roundComplete(request);
  }

  async function tick(page: Page, file: string) {
    await revealFile(page, file);
    const saved = page.waitForResponse(r => new URL(r.url()).pathname === '/api/viewed' && r.request().method() === 'PUT');
    await fileHeader(page, file).locator('.file-header-viewed input').check();
    expect((await saved).status()).toBe(204);
  }

  test.beforeEach(async ({ page, request }) => {
    await clearAllComments(request);
    await loadPage(page);
  });

  test.afterEach(async ({ request }) => {
    if (!originals.size) return;
    for (const [filePath, text] of originals) fs.writeFileSync(filePath, text);
    originals.clear();
    await roundComplete(request);
  });

  test('a viewed code file opens on the new edits, the whole file one click away', async ({ page, request }) => {
    await tick(page, 'server.go');
    await edit(request, 'server.go', text => text.replace('port = "8080"', 'port = "9090"'));

    const item = await revealFile(page, 'server.go');
    const toggle = fileHeader(page, 'server.go').locator('.file-header-toggle');
    await expect(toggle.getByRole('button', { name: 'Since viewed' })).toHaveAttribute('aria-pressed', 'true');
    await expect(diffLine(item, 38, 'old')).toContainText('"8080"');
    await expect(diffLine(item, 38)).toContainText('"9090"');
    await expect(diffLine(item, 1)).toHaveCount(0);

    await toggle.getByRole('button', { name: 'Full file' }).click();
    await expect(diffLine(item, 1)).toHaveText('package main');
  });

  test('a viewed markdown file leaves the view for the round diff and can return', async ({ page, request }) => {
    await tick(page, 'plan.md');
    await edit(request, 'plan.md', text => text + '\nA line added after viewing.\n');

    const item = await revealFile(page, 'plan.md');
    const toggle = fileHeader(page, 'plan.md').locator('.file-header-toggle');
    const sinceViewed = toggle.getByRole('button', { name: 'Since viewed' });
    await expect(sinceViewed).toHaveAttribute('aria-pressed', 'true');
    await expect(item.locator('[data-line-type="change-addition"]', { hasText: 'A line added after viewing.' })).toBeVisible();

    await page.locator('#diffToggle').click();
    await expect(sinceViewed).toHaveAttribute('aria-pressed', 'false');
    await expect(item.locator('.diff-view .line-block.diff-added', { hasText: 'A line added after viewing.' })).toBeVisible();

    await sinceViewed.click();
    await expect(sinceViewed).toHaveAttribute('aria-pressed', 'true');
    await expect(item.locator('.diff-view')).toHaveCount(0);
    await expect(item.locator('[data-line-type="change-addition"]', { hasText: 'A line added after viewing.' })).toBeVisible();
  });
});
