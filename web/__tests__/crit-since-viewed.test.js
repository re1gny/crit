'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const { viewedText, qualifies, nextViewMode } = require('../crit-since-viewed.js');

const LIMIT = 2 * 1024 * 1024;

function file(extra) {
  return Object.assign({ path: 'a.go', viewed: true, lazy: false, fileType: 'code', fileHash: 'sha256:a', content: 'a\n' }, extra);
}

test('viewedText returns the text of an explicit tick', () => {
  assert.equal(viewedText(file(), false), 'a\n');
  assert.equal(viewedText(file({ content: '' }), false), '', 'an empty file has a text');
  assert.equal(viewedText(file({ content: 'a'.repeat(LIMIT) }), false).length, LIMIT);
});

test('viewedText returns undefined when there is no text to save', () => {
  const cases = {
    'auto mark': [file(), true],
    untick: [file({ viewed: false }), false],
    'file not loaded': [file({ lazy: true }), false],
    'no hash': [file({ fileHash: '' }), false],
    image: [file({ fileType: 'image' }), false],
    binary: [file({ fileType: 'binary' }), false],
    'over the limit': [file({ content: 'a'.repeat(LIMIT + 1) }), false],
    'over the limit in bytes only': [file({ content: 'é'.repeat(LIMIT / 2 + 1) }), false],
  };
  for (const [name, args] of Object.entries(cases)) assert.equal(viewedText(...args), undefined, name);
});

const mark = { viewed: true, file_hash: 'sha256:old' };
const opts = { isCurrent: false, scope: 'all', commit: '' };

test('qualifies accepts a file that changed after its tick', () => {
  assert.equal(qualifies(mark, file(), opts), true);
  assert.equal(qualifies(mark, file({ viewed: false }), opts), true, 'the cleared box does not matter');
  for (const scope of ['branch', 'unstaged', '', undefined]) {
    assert.equal(qualifies(mark, file(), { ...opts, scope }), true, String(scope));
  }
});

test('qualifies rejects everything else', () => {
  const cases = {
    'no mark': [undefined, file(), opts],
    unticked: [{ ...mark, viewed: false }, file(), opts],
    auto: [{ ...mark, auto: true }, file(), opts],
    'mark without a hash': [{ viewed: true }, file(), opts],
    'file not loaded': [mark, file({ lazy: true }), opts],
    'file without a hash': [mark, file({ fileHash: '' }), opts],
    'edit undone back to the viewed text': [mark, file({ fileHash: mark.file_hash }), { ...opts, isCurrent: true }],
    'staged scope': [mark, file(), { ...opts, scope: 'staged' }],
    'pinned commit': [mark, file(), { ...opts, commit: 'abc' }],
  };
  for (const [name, args] of Object.entries(cases)) assert.equal(qualifies(...args), false, name);
});

test('nextViewMode', () => {
  const hunks = [{}];
  const cases = [
    ['opens on the new edits', { hunks, viewMode: 'diff', keptFull: false }, 'since-viewed'],
    ['stays on the new edits', { hunks, viewMode: 'since-viewed', keptFull: false }, 'since-viewed'],
    ['keeps the full view the reader chose', { hunks, viewMode: 'document', keptFull: true }, 'document'],
    ['leaves the mode when the full view was chosen', { hunks, viewMode: 'since-viewed', keptFull: true }, 'fallback'],
    ['leaves the mode without edits', { hunks: [], viewMode: 'since-viewed', keptFull: false }, 'fallback'],
    ['leaves the mode without a diff', { hunks: null, viewMode: 'since-viewed', keptFull: false }, 'fallback'],
    ['keeps another mode without a diff', { hunks: null, viewMode: 'source', keptFull: false }, 'source'],
  ];
  for (const [name, options, want] of cases) {
    assert.equal(nextViewMode({ ...options, fallback: 'fallback' }), want, name);
  }
});
