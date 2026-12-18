(function () {
  'use strict';

  // Which files can show only the changes made since they were ticked Viewed,
  // and when to open them that way. Pure functions: app.js owns the marks,
  // the requests and the view modes.

  // Must match maxViewedTextBytes in internal/session/viewed.go.
  var MAX_TEXT_BYTES = 2 * 1024 * 1024;

  // The text to save with a tick, or undefined when there is none to save.
  function viewedText(file, auto) {
    if (auto || !file.viewed || file.lazy || !file.fileHash) return undefined;
    if (file.fileType === 'image' || file.fileType === 'binary') return undefined;
    var text = file.content || '';
    return new TextEncoder().encode(text).length > MAX_TEXT_BYTES ? undefined : text;
  }

  // opts: { isCurrent, scope, commit }. isCurrent: the mark still describes
  // the file. The staged scope and a pinned commit show a text other than the
  // current file, which the saved text is compared with.
  function qualifies(mark, file, opts) {
    return !!(mark && mark.viewed && !mark.auto && mark.file_hash) &&
      !file.lazy && !!file.fileHash &&
      !opts.isCurrent && opts.scope !== 'staged' && !opts.commit;
  }

  // opts: { hunks, viewMode, fallback, keptFull }. keptFull: the reader chose
  // the full view for this version of the file.
  function nextViewMode(opts) {
    if (opts.hunks && opts.hunks.length && !opts.keptFull) return 'since-viewed';
    return opts.viewMode === 'since-viewed' ? opts.fallback : opts.viewMode;
  }

  var api = { viewedText: viewedText, qualifies: qualifies, nextViewMode: nextViewMode };

  if (typeof window !== 'undefined') {
    window.crit = window.crit || {};
    window.crit.sinceViewed = api;
  }
  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  }
})();
