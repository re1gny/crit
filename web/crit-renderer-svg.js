// crit-renderer-svg.js — built-in SVG renderer: .svg files get a
// Preview / Source toggle. A changed file shows its previous version and the
// current one side by side. Each is drawn as an <img>, where scripts in the
// SVG never run.
// Dependencies: window.crit.renderers, window.crit.blobView.
(function () {
  'use strict';

  function svgDataURL(source) {
    return 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(source);
  }

  // Before / After for a changed file, else the file alone.
  function previewEntries(source, previousSource) {
    var entry = function (side, text) {
      return { side: side, src: svgDataURL(text), image: true, vector: true, bytes: new TextEncoder().encode(text).length };
    };
    if (previousSource && previousSource !== source) return [entry('old', previousSource), entry('new', source)];
    return [entry('', source)];
  }

  function render(source, ctx) {
    var view = window.crit.blobView.compare(previewEntries(source, ctx.previousSource));
    return view.done.then(function () { return view.element; });
  }

  if (typeof window !== 'undefined' && window.crit && window.crit.renderers) {
    window.crit.renderers.register({
      kind: 'file',
      name: 'svg',
      label: 'Preview',
      paths: ['*.svg'],
      previousSource: true,
      render: render,
    });
  }

  if (typeof module === 'object' && module.exports) {
    module.exports = { svgDataURL: svgDataURL, previewEntries: previewEntries };
  }
})();
