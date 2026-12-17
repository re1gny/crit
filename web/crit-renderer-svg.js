// crit-renderer-svg.js — built-in SVG renderer: .svg files get a
// Preview / Source toggle. The preview draws the file as an <img>, where
// scripts in the SVG never run.
// Dependencies: window.crit.renderers.
(function () {
  'use strict';

  function svgDataURL(source) {
    return 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(source);
  }

  function render(source) {
    var frame = document.createElement('div');
    frame.className = 'crit-blob-frame';
    var img = document.createElement('img');
    img.className = 'crit-blob-image';
    img.alt = '';
    img.src = svgDataURL(source);
    frame.appendChild(img);
    return frame;
  }

  if (typeof window !== 'undefined' && window.crit && window.crit.renderers) {
    window.crit.renderers.register({
      kind: 'file',
      name: 'svg',
      label: 'Preview',
      paths: ['*.svg'],
      render: render,
    });
  }

  if (typeof module === 'object' && module.exports) {
    module.exports = { svgDataURL: svgDataURL };
  }
})();
