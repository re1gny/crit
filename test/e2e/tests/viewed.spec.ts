import { test, expect, type Page, type APIRequestContext } from '@playwright/test';
import * as fs from 'fs';
import * as path from 'path';
import { execSync } from 'child_process';
import {
  addComment, clearAllComments, loadPage, clearFocus, diffLine, expectCardOnScreen, fileHeader, fileItem, focusedFile,
  focusedRows, getReviewFilePath, hoverLine, openLineComment, pressUntil, hoveredFile, reviewScroller, revealFile, setDiffStyle,
  switchScope, treePaths, waitForScrollStable, readFixtureState, roundComplete, switchToDocumentView,
} from './helpers';

// Viewed marks live in the review file as well as per-origin localStorage, so
// a fresh browser context is not enough: clearAllComments removes the review
// folder, marks included, and every describe here calls it in beforeEach.

// Pierre items have no <details>: a collapsed file is a header with the
// `collapsed` class and no code rows in its shadow root.
function viewedBox(page: Page, filePath: string) {
  return fileHeader(page, filePath).locator('.file-header-viewed input[type="checkbox"]');
}

function treeFile(page: Page, filePath: string) {
  return page.locator(`.tree-file[data-tree-path="${filePath}"]`);
}

async function expectCollapsed(page: Page, filePath: string) {
  await expect(fileHeader(page, filePath)).toHaveClass(/\bcollapsed\b/);
  await expect(fileItem(page, filePath).locator('[data-line]')).toHaveCount(0);
}

async function expectExpanded(page: Page, filePath: string) {
  await expect(fileHeader(page, filePath)).not.toHaveClass(/\bcollapsed\b/);
  await expect(fileItem(page, filePath).locator('[data-line]').first()).toBeVisible();
}

// Load the review with no persisted viewed state and no keyboard focus.
async function loadFreshReview(page: Page) {
  await page.goto('/');
  await page.evaluate(() => {
    for (let i = localStorage.length - 1; i >= 0; i--) {
      const key = localStorage.key(i);
      if (key && key.startsWith('crit-viewed-')) localStorage.removeItem(key);
    }
  });
  await loadPage(page);
  await clearFocus(page);
}

// Collapse/expand through the header's chevron button.
async function clickChevron(page: Page, filePath: string) {
  await fileHeader(page, filePath).locator('.file-header-chevron').click();
}

// The tree must list exactly the session's files: earlier specs can add (and
// remove) files in the shared fixture, so never hard-code the count.
async function sessionPaths(page: Page, request: APIRequestContext): Promise<string[]> {
  const session = await (await request.get('/api/session?scope=all')).json();
  const paths = session.files.map((f: { path: string }) => f.path).sort();
  await expect.poll(async () => (await treePaths(page)).slice().sort()).toEqual(paths);
  return paths;
}

// ============================================================
// Viewed Checkbox — Git Mode
// ============================================================
test.describe('Viewed Checkbox — Git Mode', () => {
  test.beforeEach(async ({ page, request }) => {
    await clearAllComments(request);
    await loadPage(page);
  });

  test('each file section has a viewed checkbox', async ({ page, request }) => {
    // CodeView only mounts files near the viewport, so visit each one.
    for (const p of await sessionPaths(page, request)) {
      await revealFile(page, p);
      await expect(viewedBox(page, p)).toHaveCount(1);
    }
  });

  test('checking viewed marks the file, collapses it, and updates the tree and header count', async ({ page }) => {
    const viewedCount = page.locator('#viewedCount');
    await expect(viewedCount).toContainText('0 /');

    await revealFile(page, 'plan.md');
    await expect(viewedBox(page, 'plan.md')).not.toBeChecked();
    await expectExpanded(page, 'plan.md');
    await expect(treeFile(page, 'plan.md')).not.toHaveClass(/viewed/);
    await expect(treeFile(page, 'plan.md').locator('.tree-viewed-check')).toHaveCount(0);

    await viewedBox(page, 'plan.md').click();

    await expect(viewedBox(page, 'plan.md')).toBeChecked();
    await expectCollapsed(page, 'plan.md');
    await expect(treeFile(page, 'plan.md')).toHaveClass(/viewed/);
    await expect(treeFile(page, 'plan.md').locator('.tree-viewed-check')).toBeVisible();
    await expect(viewedCount).toContainText('1 /');
  });

  test('clicking viewed checkbox does not toggle section open/close on its own', async ({ page }) => {
    await revealFile(page, 'plan.md');
    // Collapse manually, then re-open
    await clickChevron(page, 'plan.md');
    await expectCollapsed(page, 'plan.md');
    await clickChevron(page, 'plan.md');
    await expectExpanded(page, 'plan.md');

    // Check it — collapses
    await viewedBox(page, 'plan.md').click();
    await expectCollapsed(page, 'plan.md');

    // Re-open manually
    await clickChevron(page, 'plan.md');
    await expectExpanded(page, 'plan.md');

    // Uncheck — should NOT collapse (only checking collapses)
    await viewedBox(page, 'plan.md').click();
    await expect(viewedBox(page, 'plan.md')).not.toBeChecked();
    await expectExpanded(page, 'plan.md');
  });

  test('viewed state persists across page reload', async ({ page }) => {
    await revealFile(page, 'plan.md');
    await viewedBox(page, 'plan.md').click();
    await expect(viewedBox(page, 'plan.md')).toBeChecked();

    await loadPage(page);

    await revealFile(page, 'plan.md');
    await expect(viewedBox(page, 'plan.md')).toBeChecked();
  });

  test('viewed state resets when file content changes between rounds', async ({ page, request }) => {
    const fixtureDir = readFixtureState().CRIT_FIXTURE_DIR;
    expect(fixtureDir).toBeTruthy();

    // Mark plan.md as viewed
    await revealFile(page, 'plan.md');
    await viewedBox(page, 'plan.md').click();
    await expect(viewedBox(page, 'plan.md')).toBeChecked();
    await expectCollapsed(page, 'plan.md');
    await expect(treeFile(page, 'plan.md')).toHaveClass(/viewed/);

    // Modify plan.md on disk and commit only that file: the fixture keeps
    // staged changes (utils.go, login.feature) that a plain commit would sweep
    // in. The commit is undone below so every later spec (and the mobile
    // project) sees the original fixture.
    const git = (args: string) => execSync(`git ${args}`, { cwd: fixtureDir, encoding: 'utf8' });
    const headBefore = git('rev-parse HEAD');
    const statusBefore = git('status --porcelain');
    const planPath = `${fixtureDir}/plan.md`;
    const original = fs.readFileSync(planPath, 'utf8');
    fs.writeFileSync(planPath, original + '\n## Added by test\n\nNew content.\n');
    git('add plan.md');
    git('commit -q -m "test: modify plan.md" -- plan.md');
    try {
      // Round-complete so the server picks up the file change.
      await roundComplete(request);

      // The UI refreshes: the viewed checkbox is unchecked again.
      await expect(viewedBox(page, 'plan.md')).not.toBeChecked();

      // File section should be open (uncollapsed)
      await revealFile(page, 'plan.md');
      await expectExpanded(page, 'plan.md');

      // Tree view should no longer show the viewed indicator
      await expect(treeFile(page, 'plan.md')).not.toHaveClass(/viewed/);
      await expect(treeFile(page, 'plan.md').locator('.tree-viewed-check')).toHaveCount(0);
    } finally {
      // git revert refuses while other changes are staged, so drop the commit
      // instead: move HEAD back, then restore plan.md's index entry and text.
      git('reset -q --soft HEAD~1');
      git('reset -q HEAD -- plan.md');
      fs.writeFileSync(planPath, original);
      expect(git('rev-parse HEAD')).toBe(headBefore);
      expect(git('status --porcelain')).toBe(statusBefore);
      await roundComplete(request);
    }
  });
});

// ============================================================
// Viewed Shortcut (a) — Git Mode
// ============================================================
test.describe('Viewed Shortcut — Git Mode', () => {
  test.beforeEach(async ({ page, request }) => {
    await clearAllComments(request);
    await loadFreshReview(page);
  });

  test('a toggles viewed on the keyboard-focused file', async ({ page }) => {
    const [first] = await treePaths(page);
    await page.keyboard.press('j');
    await expect(fileItem(page, first).locator('[data-selected-line]').first()).toBeAttached();

    const status = page.locator('#copyStatus');
    await page.keyboard.press('a');
    await expect(viewedBox(page, first)).toBeChecked();
    await expectCollapsed(page, first);
    await expect(status).toHaveText(`Marked ${first} viewed`);

    // Focus stays on the collapsed file, so a second press un-views it.
    await page.keyboard.press('a');
    await expect(viewedBox(page, first)).not.toBeChecked();
    await expect(status).toHaveText(`Unmarked ${first} viewed`);
  });

  test('a toggles viewed on the file under the mouse when nothing is focused', async ({ page }) => {
    const item = await revealFile(page, 'server.go');
    await hoverLine(page, item, 1);

    await page.keyboard.press('a');
    await expect(viewedBox(page, 'server.go')).toBeChecked();
    await expectCollapsed(page, 'server.go');
  });

  test('a follows the mouse once it moves after j', async ({ page }) => {
    const [first] = await treePaths(page);
    await page.keyboard.press('j');
    await expect(fileItem(page, first).locator('[data-selected-line]').first()).toBeAttached();

    const item = await revealFile(page, 'server.go');
    await hoverLine(page, item, 1);

    await page.keyboard.press('a');
    await expect(viewedBox(page, 'server.go')).toBeChecked();
    await revealFile(page, first);
    await expect(viewedBox(page, first)).not.toBeChecked();
  });

  test('keyboard focus wins while the mouse rests still over the list', async ({ page }) => {
    // j scrolls the list under the pointer; that must not hand `a` to the mouse.
    const box = await reviewScroller(page).boundingBox();
    expect(box).toBeTruthy();
    await page.mouse.move(box!.x + box!.width / 2, box!.y + box!.height - 40);
    await page.keyboard.press('j');
    await expect.poll(async () => (await focusedRows(page)).length).toBeGreaterThan(0);
    const current = focusedFile(await focusedRows(page));
    // Only meaningful if the pointer rests on a different file.
    await expect.poll(() => hoveredFile(page)).not.toBe(current);
    expect(await hoveredFile(page)).toBeTruthy();

    await page.keyboard.press('a');
    await expect(viewedBox(page, current)).toBeChecked();
    await expect(page.locator('#viewedCount')).toContainText('1 /');
  });

  test('after Esc clears the keyboard focus, a falls back to the mouse', async ({ page }) => {
    const item = await revealFile(page, 'server.go');
    await hoverLine(page, item, 1);
    await page.keyboard.press('j');
    await expect.poll(async () => (await focusedRows(page)).length).toBeGreaterThan(0);
    await page.keyboard.press('Escape');
    await expect.poll(async () => (await focusedRows(page)).length).toBe(0);

    // The pointer has not moved; whichever file is under it now gets toggled.
    const hovered = await hoveredFile(page);
    expect(hovered).toBeTruthy();
    await page.keyboard.press('a');
    await expect(viewedBox(page, hovered!)).toBeChecked();
    await expect(page.locator('#viewedCount')).toContainText('1 /');
  });

  test('once the mouse leaves the list, a falls back to the keyboard focus', async ({ page }) => {
    const [first] = await treePaths(page);
    await page.keyboard.press('j');
    await expect(fileItem(page, first).locator('[data-selected-line]').first()).toBeAttached();
    // Cross the list, then rest outside it (the file tree).
    const box = (await reviewScroller(page).boundingBox())!;
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    await page.mouse.move(box.x - 40, box.y + box.height / 2);

    await page.keyboard.press('a');
    await expect(viewedBox(page, first)).toBeChecked();
  });

  test('holding a toggles viewed once', async ({ page }) => {
    const [first] = await treePaths(page);
    await page.keyboard.press('j');
    await expect(fileItem(page, first).locator('[data-selected-line]').first()).toBeAttached();

    // A second keydown without a keyup is an auto-repeat (repeat: true).
    await page.keyboard.down('a');
    await page.keyboard.down('a');
    await page.keyboard.up('a');
    await expect(viewedBox(page, first)).toBeChecked();
  });

  test('a in visual mode leaves visual mode', async ({ page }) => {
    const [first] = await treePaths(page);
    await page.keyboard.press('j');
    await expect(fileItem(page, first).locator('[data-selected-line]').first()).toBeAttached();
    await page.keyboard.press('Shift+V');
    await expect(page.locator('body')).toHaveClass(/\bvisual-mode\b/);

    await page.keyboard.press('a');
    await expect(viewedBox(page, first)).toBeChecked();
    await expect(page.locator('body')).not.toHaveClass(/\bvisual-mode\b/);
  });

  test('a in visual mode keeps the focused line when the file stays open', async ({ page }) => {
    const [first] = await treePaths(page);
    await page.keyboard.press('j');
    await expect(fileItem(page, first).locator('[data-selected-line]').first()).toBeAttached();
    // Viewed and collapsed, then expanded again: un-viewing it leaves it open.
    await page.keyboard.press('a');
    await page.keyboard.press('o');
    await expectExpanded(page, first);
    await page.keyboard.press('Shift+V');
    await expect(page.locator('body')).toHaveClass(/\bvisual-mode\b/);

    await page.keyboard.press('a');
    await expect(viewedBox(page, first)).not.toBeChecked();
    await expect(page.locator('body')).not.toHaveClass(/\bvisual-mode\b/);
    await expect(fileItem(page, first).locator('[data-selected-line]').first()).toBeAttached();
  });

  test('a does nothing without keyboard focus or a hovered file', async ({ page }) => {
    await page.keyboard.press('a');
    await expect(page.locator('#viewedCount')).toContainText('0 /');
  });

  test('j after a continues past the viewed file, not from the top', async ({ page }) => {
    const paths = await treePaths(page);
    await page.keyboard.press('j');
    await expect.poll(async () => (await focusedRows(page)).length).toBeGreaterThan(0);
    const firstFile = focusedFile(await focusedRows(page));
    // Walk into the next file so there is a focusable file on both sides.
    await pressUntil(page, 'j', async () => focusedFile(await focusedRows(page)) !== firstFile, { state: () => focusedRows(page) });
    const current = focusedFile(await focusedRows(page));

    await page.keyboard.press('a');
    await expectCollapsed(page, current);

    await page.keyboard.press('j');
    await expect.poll(async () => paths.indexOf(focusedFile(await focusedRows(page))))
      .toBeGreaterThan(paths.indexOf(current));
  });

  test('viewed checkbox tooltip names the shortcut', async ({ page }) => {
    const [first] = await treePaths(page);
    await revealFile(page, first);
    await expect(fileHeader(page, first).locator('.file-header-viewed')).toHaveAttribute('title', 'Viewed (a)');
  });
});

// ============================================================
// Collapse Shortcut (o) — Git Mode
// ============================================================
test.describe('Collapse Shortcut — Git Mode', () => {
  test.beforeEach(async ({ page, request }) => {
    await clearAllComments(request);
    await loadFreshReview(page);
  });

  test('o collapses and expands the keyboard-focused file without marking it viewed', async ({ page }) => {
    await page.keyboard.press('j');
    await expect.poll(async () => (await focusedRows(page)).length).toBeGreaterThan(0);
    const current = focusedFile(await focusedRows(page));

    const status = page.locator('#copyStatus');
    await page.keyboard.press('o');
    await expectCollapsed(page, current);
    await expect(viewedBox(page, current)).not.toBeChecked();
    await expect(status).toHaveText(`Collapsed ${current}`);

    await page.keyboard.press('o');
    await expectExpanded(page, current);
    await expect(status).toHaveText(`Expanded ${current}`);
  });

  test('o collapses the file under the mouse when nothing is focused', async ({ page }) => {
    const item = await revealFile(page, 'server.go');
    await hoverLine(page, item, 1);

    await page.keyboard.press('o');
    await expectCollapsed(page, 'server.go');
  });

  test('chevron tooltip names the shortcut', async ({ page }) => {
    const [first] = await treePaths(page);
    await revealFile(page, first);
    await expect(fileHeader(page, first).locator('.file-header-chevron')).toHaveAttribute('title', 'Collapse or expand (o)');
  });

  for (const how of ['o', 'viewed checkbox'] as const) {
    test(`collapsing mid-file with ${how} brings its header back to the top`, async ({ page }) => {
      const item = await revealFile(page, 'server.go');
      // Scroll partway into the file so its header is stuck at the top.
      const scroller = reviewScroller(page);
      await scroller.evaluate((el, path) => {
        const host = Array.from(el.querySelectorAll('diffs-container'))
          .find(h => h.querySelector(`.pierre-file-header[data-file-path="${path}"]`))!;
        el.scrollTop += host.getBoundingClientRect().top - el.getBoundingClientRect().top + 300;
      }, 'server.go');
      await waitForScrollStable(page);
      const listTop = (await scroller.boundingBox())!.y;
      expect((await item.boundingBox())!.y).toBeLessThan(listTop - 100);

      if (how === 'o') {
        await hoverLine(page, item, 30);
        await page.keyboard.press('o');
      } else {
        await viewedBox(page, 'server.go').click();
      }
      await expectCollapsed(page, 'server.go');
      await waitForScrollStable(page);
      await expect.poll(async () => Math.abs((await item.boundingBox())!.y - listTop)).toBeLessThan(2);
    });
  }

  // A mounted rendered document keeps its reader anchor while it resizes.
  // Collapsing hides it, and a hidden section must not pull the list away
  // from the collapsed header.
  test('collapsing a document mid-file with o brings its header back to the top', async ({ page }) => {
    const doc = await switchToDocumentView(page);
    const item = fileItem(page, 'plan.md');
    const scroller = reviewScroller(page);
    await scroller.evaluate((el) => {
      const host = Array.from(el.querySelectorAll('diffs-container'))
        .find(h => h.querySelector('.pierre-file-header[data-file-path="plan.md"]'))!;
      el.scrollTop += host.getBoundingClientRect().top - el.getBoundingClientRect().top + 300;
    });
    await waitForScrollStable(page);
    const listTop = (await scroller.boundingBox())!.y;
    expect((await item.boundingBox())!.y).toBeLessThan(listTop - 100);

    const box = (await doc.locator('.document-wrapper').boundingBox())!;
    await page.mouse.move(box.x + box.width / 2, listTop + 200);
    await page.keyboard.press('o');
    await expect(fileHeader(page, 'plan.md')).toHaveClass(/\bcollapsed\b/);
    await waitForScrollStable(page);
    await expect.poll(async () => Math.abs((await item.boundingBox())!.y - listTop)).toBeLessThan(2);
  });
});

// ============================================================
// Collapse/Expand All — Git Mode
// ============================================================
test.describe('Collapse/Expand All — Git Mode', () => {
  test.beforeEach(async ({ page, request }) => {
    await clearAllComments(request);
    await loadPage(page);
  });

  test('collapse all closes every file section and expand all reopens them', async ({ page, request }) => {
    const btn = page.locator('.file-tree-collapse-btn');
    await expect(btn).toBeVisible();
    const paths = await sessionPaths(page, request);

    // Some sections start expanded
    await expect(page.locator('.pierre-file-header:not(.collapsed)').first()).toBeVisible();

    await btn.click();

    // Collapsed files are header-only, so all of them fit on screen at once:
    // every file is mounted and every one is collapsed with no code rows.
    await expect(page.locator('.pierre-file-header')).toHaveCount(paths.length);
    await expect(page.locator('.pierre-file-header.collapsed')).toHaveCount(paths.length);
    await expect(page.locator('diffs-container [data-line]')).toHaveCount(0);

    // Now expand all
    await btn.click();

    // Every file is expanded again (visit each — only nearby files mount).
    for (const p of paths) {
      await revealFile(page, p);
      await expect(fileHeader(page, p)).not.toHaveClass(/\bcollapsed\b/);
    }
  });
});

test.describe('Viewed marks in the review file', () => {
  test.beforeEach(async ({ request }) => {
    await clearAllComments(request);
  });

  async function savedMarks(request: APIRequestContext) {
    const response = await request.get('/api/viewed');
    await expect(response).toBeOK();
    return (await response.json()).files as Record<string, { viewed: boolean; auto?: boolean; file_hash?: string }>;
  }

  async function clearViewedStorage(page: Page) {
    await page.evaluate(() => {
      for (let i = localStorage.length - 1; i >= 0; i--) {
        const key = localStorage.key(i);
        if (key && key.startsWith('crit-viewed-')) localStorage.removeItem(key);
      }
    });
  }

  test('a tick survives losing localStorage, as a new port would', async ({ page, request }) => {
    await loadFreshReview(page);
    const [filePath] = await treePaths(page);
    await revealFile(page, filePath);

    const saved = page.waitForResponse(r => new URL(r.url()).pathname === '/api/viewed' && r.request().method() === 'PUT');
    await viewedBox(page, filePath).check();
    expect((await saved).status()).toBe(204);
    expect((await savedMarks(request))[filePath].viewed).toBe(true);

    await clearViewedStorage(page);
    await loadPage(page);
    await revealFile(page, filePath);
    await expect(viewedBox(page, filePath)).toBeChecked();
  });

  test('an untick is saved and survives losing localStorage', async ({ page, request }) => {
    await loadFreshReview(page);
    const [filePath] = await treePaths(page);
    await revealFile(page, filePath);
    await viewedBox(page, filePath).check();
    await expect.poll(async () => (await savedMarks(request))[filePath]?.viewed).toBe(true);

    await viewedBox(page, filePath).uncheck();
    await expect.poll(async () => (await savedMarks(request))[filePath]?.viewed).toBe(false);

    await clearViewedStorage(page);
    await loadPage(page);
    await revealFile(page, filePath);
    await expect(viewedBox(page, filePath)).not.toBeChecked();
  });

  test('a toggle over a saved mark survives a scope reload', async ({ page, request }) => {
    await loadFreshReview(page);
    const [filePath] = await treePaths(page);
    await revealFile(page, filePath);
    await viewedBox(page, filePath).check();
    await expect.poll(async () => (await savedMarks(request))[filePath]?.viewed).toBe(true);

    await loadPage(page);
    await revealFile(page, filePath);
    await expect(viewedBox(page, filePath)).toBeChecked();
    await viewedBox(page, filePath).uncheck();
    await expect.poll(async () => (await savedMarks(request))[filePath]?.viewed).toBe(false);

    const scopeButton = (scope: string) => page.locator(`#scopeToggle .toggle-btn[data-scope="${scope}"]`);
    await scopeButton('branch').click();
    await expect(scopeButton('branch')).toHaveClass(/active/);
    await scopeButton('all').click();
    await expect(scopeButton('all')).toHaveClass(/active/);
    await revealFile(page, filePath);
    await expect(viewedBox(page, filePath)).not.toBeChecked();
  });

  test('a saved mark is restored when localStorage access throws', async ({ page, request }) => {
    await loadFreshReview(page);
    const [filePath] = await treePaths(page);
    const put = await request.put('/api/viewed', { data: { files: [{ path: filePath, viewed: true }] } });
    expect(put.status()).toBe(204);

    // Some privacy modes block storage, so reading it throws.
    await page.addInitScript(() => {
      const getItem = Storage.prototype.getItem;
      Storage.prototype.getItem = function(key: string) {
        if (key.startsWith('crit-viewed-')) throw new DOMException('blocked', 'SecurityError');
        return getItem.call(this, key);
      };
    });
    await loadPage(page);
    await revealFile(page, filePath);
    await expect(viewedBox(page, filePath)).toBeChecked();
  });

  test('a mark on other content is not restored', async ({ page, request }) => {
    await loadFreshReview(page);
    const [filePath] = await treePaths(page);
    const put = await request.put('/api/viewed', {
      data: { files: [{ path: filePath, viewed: true, file_hash: 'sha256:other-content' }] },
    });
    expect(put.status()).toBe(204);

    await clearViewedStorage(page);
    await loadPage(page);
    await revealFile(page, filePath);
    await expect(viewedBox(page, filePath)).not.toBeChecked();
  });
});

test.describe('Since viewed — Git Mode', () => {
  const FILE = 'routes.go';
  const originals = new Map<string, string>();

  // Fixture files are edited in the working tree and put back in afterEach, so
  // no commit is left for later specs.
  function write(file: string, change: (text: string) => string) {
    const filePath = path.join(readFixtureState().CRIT_FIXTURE_DIR, file);
    const text = fs.readFileSync(filePath, 'utf8');
    if (!originals.has(filePath)) originals.set(filePath, text);
    const changed = change(text);
    expect(changed).not.toBe(text);
    fs.writeFileSync(filePath, changed);
  }

  async function nextRound(request: APIRequestContext, file: string, change: (text: string) => string) {
    write(file, change);
    await roundComplete(request);
  }

  // Line 31 of routes.go, in the long unchanged stretch of its full diff.
  const editCategories = (status: string) => (text: string) =>
    text.replace(/(func handleCategories.*\n\tw\.WriteHeader\()[^)]*/, `$1${status}`);
  // Line 43.
  const editSettings = (text: string) =>
    text.replace(/(func handleSettings.*\n\tw\.WriteHeader\()[^)]*/, '$1http.StatusGone');

  async function tick(page: Page, file: string) {
    await revealFile(page, file);
    const saved = page.waitForResponse(r => new URL(r.url()).pathname === '/api/viewed' && r.request().method() === 'PUT');
    await viewedBox(page, file).check();
    expect((await saved).status()).toBe(204);
  }

  function viewButton(page: Page, name: string, file = FILE) {
    return fileHeader(page, file).locator('.file-header-toggle').getByRole('button', { name });
  }

  async function expectSinceViewed(page: Page, file = FILE) {
    await revealFile(page, file);
    await expect(viewButton(page, 'Since viewed', file)).toHaveAttribute('aria-pressed', 'true');
  }

  function changedRows(page: Page, file = FILE) {
    return fileItem(page, file).locator('[data-line-type="change-addition"][data-line], [data-line-type="change-deletion"][data-line]');
  }

  test.beforeEach(async ({ page, request }) => {
    await clearAllComments(request);
    await loadFreshReview(page);
  });

  test.afterEach(async ({ request }) => {
    if (!originals.size) return;
    for (const [filePath, text] of originals) fs.writeFileSync(filePath, text);
    originals.clear();
    await roundComplete(request);
  });

  test('an edited file opens on the new edit, with the full diff one click away', async ({ page, request }) => {
    await tick(page, FILE);
    await nextRound(request, FILE, editCategories('http.StatusAccepted'));

    await expectSinceViewed(page);
    await expect(viewedBox(page, FILE)).not.toBeChecked();
    await expectExpanded(page, FILE);
    const item = fileItem(page, FILE);
    await expect(changedRows(page)).toHaveCount(2);
    await expect(diffLine(item, 31, 'old')).toContainText('http.StatusOK');
    await expect(diffLine(item, 31)).toContainText('http.StatusAccepted');

    await viewButton(page, 'Full diff').click();
    await expect(viewButton(page, 'Full diff')).toHaveAttribute('aria-pressed', 'true');
    await expect(diffLine(item, 4)).toHaveAttribute('data-line-type', 'change-addition');

    await viewButton(page, 'Since viewed').click();
    await expect(diffLine(item, 4)).toHaveCount(0);
    await expect(changedRows(page)).toHaveCount(2);
  });

  test('edits of two rounds show together, also after a page reload', async ({ page, request }) => {
    await tick(page, FILE);
    await nextRound(request, FILE, editCategories('http.StatusAccepted'));
    await expectSinceViewed(page);
    await nextRound(request, FILE, editSettings);

    await expect(changedRows(page)).toHaveCount(4);
    await loadPage(page);
    await expectSinceViewed(page);
    await expect(changedRows(page)).toHaveCount(4);
  });

  test('the full diff stays chosen until the file changes again', async ({ page, request }) => {
    await tick(page, FILE);
    await nextRound(request, FILE, editCategories('http.StatusAccepted'));
    await expectSinceViewed(page);
    await viewButton(page, 'Full diff').click();

    // The edit of another file proves that the page took the round.
    await nextRound(request, 'legacy.go', text => text.replace('func New1()', 'func Renamed1()'));
    await expect((await revealFile(page, 'legacy.go')).getByText('Renamed1')).toBeAttached();
    await revealFile(page, FILE);
    await expect(viewButton(page, 'Full diff')).toHaveAttribute('aria-pressed', 'true');

    await nextRound(request, FILE, editSettings);
    await expectSinceViewed(page);
  });

  test('ticking again starts over from the text on screen', async ({ page, request }) => {
    await tick(page, FILE);
    await nextRound(request, FILE, editCategories('http.StatusAccepted'));
    await expectSinceViewed(page);
    await tick(page, FILE);
    await expectCollapsed(page, FILE);
    await expect(viewButton(page, 'Since viewed')).toHaveCount(0);

    await nextRound(request, FILE, editSettings);
    await expectSinceViewed(page);
    await expect(changedRows(page)).toHaveCount(2);
    await expect(diffLine(fileItem(page, FILE), 43)).toContainText('http.StatusGone');
  });

  test('an edit that was undone leaves nothing new to show', async ({ page, request }) => {
    await tick(page, FILE);
    await nextRound(request, FILE, editCategories('http.StatusAccepted'));
    await expectSinceViewed(page);
    await nextRound(request, FILE, editCategories('http.StatusOK'));

    await expect(viewButton(page, 'Since viewed')).toHaveCount(0);
    await revealFile(page, FILE);
    await expect(diffLine(fileItem(page, FILE), 4)).toHaveAttribute('data-line-type', 'change-addition');
  });

  test('a line removed from a new file shows on the old side of a split diff', async ({ page, request }) => {
    await setDiffStyle(page, 'split');
    await tick(page, 'handler.js');
    await nextRound(request, 'handler.js', text => text.slice(text.indexOf('\n') + 1));

    await expectSinceViewed(page, 'handler.js');
    const item = fileItem(page, 'handler.js');
    await expect(item.locator('code[data-deletions] [data-line="1"]')).toContainText('Request handler');
    await expect(changedRows(page, 'handler.js')).toHaveCount(1);
  });

  test('a file that was viewed empty shows its first lines as new', async ({ page, request }) => {
    const put = await request.put('/api/viewed', {
      data: { files: [{
        path: FILE, viewed: true, content: '',
        file_hash: 'sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855',
      }] },
    });
    expect(put.status()).toBe(204);
    await loadPage(page);
    await expectSinceViewed(page);
    const item = fileItem(page, FILE);
    await expect(diffLine(item, 1)).toHaveAttribute('data-line-type', 'change-addition');
    await expect(diffLine(item, 1)).toHaveText('package main');
  });

  test('a comment outside the new edits is set apart and opens the full diff', async ({ page, request }) => {
    await tick(page, FILE);
    await nextRound(request, FILE, editCategories('http.StatusAccepted'));
    const outside = await addComment(request, FILE, 4, 'On an earlier change');
    const inside = await addComment(request, FILE, 31, 'On the new edit');
    await loadPage(page);
    await expectSinceViewed(page);

    const item = fileItem(page, FILE);
    const block = item.locator('.outdated-diff-comments');
    await expect(block.locator('.comment-card')).toHaveCount(1);
    await expect(block.locator('.outdated-badge')).toHaveText('Outside new changes');
    await expect(block).toContainText('On an earlier change');

    await page.locator('#commentCount').click();
    const panelCard = (id: string) => page.locator(`.panel-comment-block .comment-card[data-comment-id="${id}"]`);
    await panelCard(inside.id).click();
    await expectCardOnScreen(page, inside.id);
    await expect(viewButton(page, 'Since viewed')).toHaveAttribute('aria-pressed', 'true');

    await panelCard(outside.id).click();
    await expect(viewButton(page, 'Full diff')).toHaveAttribute('aria-pressed', 'true');
    await expectCardOnScreen(page, outside.id);
    await expect(block).toHaveCount(0);
  });

  test('an unsent comment outside the new edits keeps the full diff open', async ({ page, request }) => {
    const form = await openLineComment(page, await revealFile(page, FILE), 4);
    await form.locator('textarea').fill('Half a thought');
    await tick(page, FILE);
    await nextRound(request, FILE, editCategories('http.StatusAccepted'));

    // A round closes open forms; their drafts come back with the page.
    await loadPage(page);
    await revealFile(page, FILE);
    await expect(viewButton(page, 'Full diff')).toHaveAttribute('aria-pressed', 'true');
    await expect(form.locator('textarea')).toHaveValue('Half a thought');
  });

  test('removed lines cannot be commented on', async ({ page, request }) => {
    await tick(page, FILE);
    await nextRound(request, FILE, editCategories('http.StatusAccepted'));
    await expectSinceViewed(page);

    const item = fileItem(page, FILE);
    await (await hoverLine(page, item, 31, 'old')).click();
    await expect(page.getByText('Switch to the full diff to comment on removed lines.')).toBeVisible();
    await expect(item.locator('.comment-form')).toHaveCount(0);
  });

  for (const [scope, file] of [['staged', 'utils.go'], ['branch', FILE]]) {
    test(`a tick in the ${scope} scope saves no text of a file with edits that scope leaves out`, async ({ page, request }) => {
      await nextRound(request, file, text => text + '\n// not committed or staged\n');
      await loadPage(page);
      await switchScope(page, scope);
      await tick(page, file);

      const marks = (await (await request.get('/api/viewed')).json()).files;
      expect(marks[file].viewed).toBe(true);
      const diff = await request.get(`/api/file/diff?path=${file}&since=viewed`);
      expect(diff.status()).toBe(404);
    });
  }

  test('in the branch scope the other view is named after the branch', async ({ page, request }) => {
    await tick(page, FILE);
    await nextRound(request, FILE, editCategories('http.StatusAccepted'));
    await expectSinceViewed(page);
    await switchScope(page, 'branch');

    await expectSinceViewed(page);
    await expect(viewButton(page, 'Full diff')).toHaveCount(0);
    await viewButton(page, 'Branch diff').click();
    await expect(viewButton(page, 'Branch diff')).toHaveAttribute('aria-pressed', 'true');
    await expect(diffLine(fileItem(page, FILE), 4)).toHaveAttribute('data-line-type', 'change-addition');
  });

  test('a comparison that takes too long does not hold up the page', async ({ page, request }) => {
    await tick(page, FILE);
    await nextRound(request, FILE, editCategories('http.StatusAccepted'));
    await expectSinceViewed(page);
    await page.route(url => url.searchParams.get('since') === 'viewed', () => { /* never answered */ });

    await loadPage(page);
    const item = await revealFile(page, FILE);
    await expect(diffLine(item, 4)).toHaveAttribute('data-line-type', 'change-addition');
    await expect(viewButton(page, 'Since viewed')).toHaveCount(0);
  });

  test('the full diff opens when the viewed text is gone', async ({ page, request }) => {
    await tick(page, FILE);
    await nextRound(request, FILE, editCategories('http.StatusAccepted'));
    await expectSinceViewed(page);
    fs.rmSync(path.join(path.dirname(await getReviewFilePath(request)), 'viewed'), { recursive: true });

    await loadPage(page);
    const item = await revealFile(page, FILE);
    await expect(diffLine(item, 4)).toHaveAttribute('data-line-type', 'change-addition');
    await expect(viewButton(page, 'Since viewed')).toHaveCount(0);
    await expect(page.getByRole('alert').filter({ visible: true })).toHaveCount(0);
  });
});
