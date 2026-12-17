package session

// FileBlob returns the bytes of a session file: side "new" is the reviewed
// version, side "old" is the diff base (the previous round in files mode).
// ok is false when that side does not exist.
func (s *Session) FileBlob(path, side string) ([]byte, bool) {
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
