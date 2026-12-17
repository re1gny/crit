const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');

const { svgDataURL, previewEntries } = require(path.join(__dirname, '..', 'crit-renderer-svg.js'));

test('svgDataURL encodes the whole source', () => {
  assert.equal(
    svgDataURL('<svg><text>a#b</text></svg>'),
    'data:image/svg+xml;charset=utf-8,%3Csvg%3E%3Ctext%3Ea%23b%3C%2Ftext%3E%3C%2Fsvg%3E',
  );
});

test('previewEntries compares a changed file with its previous version', () => {
  assert.deepEqual(previewEntries('<svg>б</svg>', '<svg>a</svg>').map((e) => [e.side, e.bytes, e.vector]), [['old', 12], ['new', 13]].map(([side, bytes]) => [side, bytes, true]));
});

for (const previous of ['', '<svg/>']) {
  test('previewEntries shows the file alone when the previous version is ' + (previous ? 'the same' : 'missing'), () => {
    assert.deepEqual(previewEntries('<svg/>', previous).map((e) => e.side), ['']);
  });
}
