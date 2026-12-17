// crit-blob-view.js — the view of a file the page cannot show as text:
// images before / after side by side, other binary files as their sizes.
// Bytes come from GET /api/file/blob.
// Dependencies: none.
(function () {
  'use strict';

  var SIDES = ['old', 'new'];
  var SIDE_LABELS = { old: 'Before', new: 'After' };

  // query holds the diff's scope and commit, as /api/file/diff takes them,
  // and v, which changes whenever a side may have: the browser keeps images
  // by URL. Empty values are left out.
  function blobURL(path, side, query) {
    var url = '/api/file/blob?path=' + encodeURIComponent(path) + '&side=' + side;
    Object.keys(query || {}).forEach(function (key) {
      if (query[key]) url += '&' + key + '=' + encodeURIComponent(query[key]);
    });
    return url;
  }

  function formatBytes(n) {
    if (n < 1024) return n + ' B';
    if (n < 1024 * 1024) return (n / 1024).toFixed(1) + ' KB';
    return (n / (1024 * 1024)).toFixed(1) + ' MB';
  }

  // A side the file does not have (an added file has no Before) answers 404
  // and leaves the view.
  function buildSide(path, side, showImage, query) {
    var url = blobURL(path, side, query);
    var figure = document.createElement('figure');
    figure.className = 'crit-blob-side';
    var caption = document.createElement('figcaption');
    caption.className = 'crit-blob-caption';
    var label = document.createElement('span');
    label.className = 'crit-blob-label crit-blob-label-' + side;
    label.textContent = SIDE_LABELS[side];
    var meta = document.createElement('span');
    meta.className = 'crit-blob-meta';
    caption.append(label, meta);
    figure.appendChild(caption);

    var details = [fetch(url, { method: 'HEAD' }).then(function (res) {
      if (!res.ok) throw new Error('HTTP ' + res.status);
      return formatBytes(Number(res.headers.get('Content-Length')));
    })];
    if (showImage) {
      var frame = document.createElement('div');
      frame.className = 'crit-blob-frame';
      var img = document.createElement('img');
      img.className = 'crit-blob-image';
      img.alt = SIDE_LABELS[side] + ': ' + path;
      img.src = url;
      frame.appendChild(img);
      figure.appendChild(frame);
      details.unshift(img.decode().then(function () {
        return img.naturalWidth + ' \u00d7 ' + img.naturalHeight;
      }));
    }
    var done = Promise.all(details).then(function (parts) {
      meta.textContent = parts.join(' \u00b7 ');
      return true;
    }, function () {
      figure.remove();
      return false;
    });
    return { element: figure, done: done };
  }

  // options: image (show the pictures), sides (default both; a side the file
  // lacks still leaves the view), query (see blobURL).
  function build(path, options) {
    var view = document.createElement('div');
    view.className = 'crit-blob-view';
    var built = (options.sides || SIDES).map(function (side) {
      return buildSide(path, side, options.image, options.query);
    });
    built.forEach(function (s) { view.appendChild(s.element); });
    var done = Promise.all(built.map(function (s) { return s.done; })).then(function (shown) {
      if (shown.indexOf(true) !== -1) return;
      var empty = document.createElement('div');
      empty.className = 'crit-blob-empty';
      empty.textContent = 'The file contents are not available.';
      view.appendChild(empty);
    });
    return { element: view, done: done };
  }

  var api = { build: build, blobURL: blobURL, formatBytes: formatBytes };

  if (typeof window !== 'undefined') {
    window.crit = window.crit || {};
    window.crit.blobView = api;
  }

  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  }
})();
