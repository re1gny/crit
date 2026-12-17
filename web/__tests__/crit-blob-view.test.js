const test = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');

const { blobURL, formatBytes } = require(path.join(__dirname, '..', 'crit-blob-view.js'));

test('blobURL encodes the path and adds only the query values that are set', () => {
  assert.equal(blobURL('img/a b.png', 'old'), '/api/file/blob?path=img%2Fa%20b.png&side=old');
  assert.equal(
    blobURL('logo.png', 'new', { scope: 'staged', commit: '', v: 'sha:1' }),
    '/api/file/blob?path=logo.png&side=new&scope=staged&v=sha%3A1',
  );
});

for (const { bytes, expected } of [
  { bytes: 0, expected: '0 B' },
  { bytes: 1023, expected: '1023 B' },
  { bytes: 1536, expected: '1.5 KB' },
  { bytes: 5 * 1024 * 1024, expected: '5.0 MB' },
]) {
  test('formatBytes(' + bytes + ') = ' + expected, () => {
    assert.equal(formatBytes(bytes), expected);
  });
}
