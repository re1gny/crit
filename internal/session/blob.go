package session

import "path/filepath"

// FileBlob returns the bytes of a file on one side of the diff the page shows
// for scope and commit (as /api/file/diff reads them): side "new" is the
// reviewed version, side "old" is the diff base (the previous round in files
// mode). ok is false when that side does not exist.
func (s *Session) FileBlob(path, side, scope, commit string) ([]byte, bool) {
	// The scoped reads below join path to the repository root.
	if !filepath.IsLocal(path) {
		return nil, false
	}
	if commit != "" || scope == "staged" || scope == "unstaged" {
		if previous, content, ok := s.scopedBlobContents(path, scope, commit); ok {
			if side == "new" {
				return []byte(content), content != ""
			}
			return []byte(previous), previous != ""
		}
	}

	s.mu.RLock()
	f := s.fileByPathLocked(path)
	s.mu.RUnlock()
	if f == nil {
		return nil, false
	}
	if err := s.ensureFileLoaded(f); err != nil {
		return nil, false
	}

	s.mu.RLock()
	status, oldPath, content, previous, orphaned := f.Status, f.OldPath, f.Content, f.PreviousContent, f.Orphaned
	mode, focus, baseRef, repoRoot, vc := s.Mode, s.Focus, s.BaseRef, s.RepoRoot, s.VCS
	s.mu.RUnlock()

	if orphaned {
		return nil, false
	}
	if side == "new" {
		return []byte(content), status != "deleted"
	}
	if mode != "git" {
		return []byte(previous), previous != ""
	}
	base := gitBaseContentForMarkdown(s, focus, path, oldPath, status, baseRef, repoRoot, vc)
	return []byte(base), base != ""
}

// scopedBlobContents returns both sides of a staged, unstaged or commit-pinned
// diff; ok is false when the session's own diff applies instead.
func (s *Session) scopedBlobContents(path, scope, commit string) (previous, content string, ok bool) {
	_, worktree, oldPath, _, repoRoot := s.loadScopedFileState(path, scope, commit)
	s.mu.RLock()
	vc := s.VCS
	s.mu.RUnlock()
	if commit != "" {
		return commitDiffContents(path, oldPath, commit, repoRoot, vc)
	}
	return scopedDiffContents(path, scope, repoRoot, worktree, vc)
}
