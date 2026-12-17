const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');

const { svgDataURL } = require(path.join(__dirname, '..', 'crit-renderer-svg.js'));

test('svgDataURL encodes the whole source', () => {
  assert.equal(
    svgDataURL('<svg><text>a#b</text></svg>'),
    'data:image/svg+xml;charset=utf-8,%3Csvg%3E%3Ctext%3Ea%23b%3C%2Ftext%3E%3C%2Fsvg%3E',
  );
});
