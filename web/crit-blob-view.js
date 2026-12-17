// crit-blob-view.js — the view of a file the page cannot show as text:
// images before / after side by side, other binary files as their sizes.
// Bytes come from GET /api/file/blob. SVG keeps its line diff and gets this
// view as a "Preview" file renderer.
// Dependencies: window.crit.renderers (optional, for the SVG preview).
(function () {
  'use strict';

  var SIDES = ['old', 'new'];
  var SIDE_LABELS = { old: 'Before', new: 'After' };

  function blobURL(path, side, version) {
    return '/api/file/blob?path=' + encodeURIComponent(path) + '&side=' + side +
      (version ? '&v=' + encodeURIComponent(version) : '');
  }

  function formatBytes(n) {
    if (n < 1024) return n + ' B';
    if (n < 1024 * 1024) return (n / 1024).toFixed(1) + ' KB';
    return (n / (1024 * 1024)).toFixed(1) + ' MB';
  }

  // A side the file does not have (an added file has no Before) answers 404
  // and leaves the view.
  function buildSide(path, side, showImage, version) {
    var url = blobURL(path, side, version);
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

  // version changes when either side may have changed, so the browser does
  // not reuse an image it loaded for the same URL earlier in the page.
  // sides defaults to both; a side the file lacks still leaves the view.
  function build(path, showImage, version, sides) {
    var view = document.createElement('div');
    view.className = 'crit-blob-view';
    var built = (sides || SIDES).map(function (side) { return buildSide(path, side, showImage, version); });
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

  function sourceVersion(source) {
    var h = 5381;
    for (var i = 0; i < source.length; i++) h = ((h * 33) ^ source.charCodeAt(i)) >>> 0;
    return h.toString(36);
  }

  var api = { build: build, blobURL: blobURL, formatBytes: formatBytes };

  if (typeof window !== 'undefined') {
    window.crit = window.crit || {};
    window.crit.blobView = api;
    if (window.crit.renderers) {
      window.crit.renderers.register({
        kind: 'file',
        name: 'svg',
        label: 'Preview',
        paths: ['*.svg'],
        render: function (source, ctx) {
          var view = build(ctx.path, true, sourceVersion(source));
          return view.done.then(function () { return view.element; });
        },
      });
    }
  }

  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  }
})();
