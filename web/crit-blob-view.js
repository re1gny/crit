// crit-blob-view.js — the view of a file the page cannot show as text, and
// of rendered images: before / after side by side in frames of one height,
// other binary files as their sizes. Bytes of binary files come from
// GET /api/file/blob; crit-renderer-svg.js passes data: URLs.
// Dependencies: none.
(function () {
  'use strict';

  var SIDES = ['old', 'new'];
  var SIDE_LABELS = { old: 'Before', new: 'After' };
  // A raster image this small is an icon: scaled up to the frame, its pixels
  // stay sharp instead of blurring.
  var PIXELATED_MAX_SIZE = 64;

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

  // entry: side ('old' | 'new', or none for a single unlabeled image), src,
  // image (draw it), vector (scales without pixels), alt, bytes (a number or
  // a Promise of one; a rejected Promise means the side does not exist, and
  // the figure leaves the view).
  function buildFigure(entry) {
    var figure = document.createElement('figure');
    figure.className = 'crit-blob-side';
    var caption = document.createElement('figcaption');
    caption.className = 'crit-blob-caption';
    if (entry.side) {
      var label = document.createElement('span');
      label.className = 'crit-blob-label crit-blob-label-' + entry.side;
      label.textContent = SIDE_LABELS[entry.side];
      caption.appendChild(label);
    }
    var meta = document.createElement('span');
    meta.className = 'crit-blob-meta';
    caption.appendChild(meta);
    figure.appendChild(caption);

    var details = [Promise.resolve(entry.bytes).then(formatBytes)];
    if (entry.image) {
      var frame = document.createElement('div');
      frame.className = 'crit-blob-frame';
      var img = document.createElement('img');
      img.className = 'crit-blob-image';
      img.alt = entry.alt || '';
      img.src = entry.src;
      frame.appendChild(img);
      figure.appendChild(frame);
      details.unshift(img.decode().then(function () {
        if (!entry.vector && Math.max(img.naturalWidth, img.naturalHeight) <= PIXELATED_MAX_SIZE) {
          img.classList.add('crit-blob-image-pixelated');
        }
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

  // The figures side by side; when none can be shown, a note says so.
  function compare(entries) {
    var view = document.createElement('div');
    view.className = 'crit-blob-view';
    var built = entries.map(buildFigure);
    built.forEach(function (b) { view.appendChild(b.element); });
    var done = Promise.all(built.map(function (b) { return b.done; })).then(function (shown) {
      if (shown.indexOf(true) !== -1) return;
      var empty = document.createElement('div');
      empty.className = 'crit-blob-empty';
      empty.textContent = 'The file contents are not available.';
      view.appendChild(empty);
    });
    return { element: view, done: done };
  }

  // A side the file does not have (an added file has no Before) answers 404
  // and leaves the view.
  function headBytes(url) {
    return fetch(url, { method: 'HEAD' }).then(function (res) {
      if (!res.ok) throw new Error('HTTP ' + res.status);
      return Number(res.headers.get('Content-Length'));
    });
  }

  // options: image (show the pictures), sides (default both), query (see
  // blobURL).
  function build(path, options) {
    return compare((options.sides || SIDES).map(function (side) {
      var url = blobURL(path, side, options.query);
      return { side: side, src: url, image: options.image, alt: SIDE_LABELS[side] + ': ' + path, bytes: headBytes(url) };
    }));
  }

  var api = { build: build, compare: compare, blobURL: blobURL, formatBytes: formatBytes };

  if (typeof window !== 'undefined') {
    window.crit = window.crit || {};
    window.crit.blobView = api;
  }

  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  }
})();
