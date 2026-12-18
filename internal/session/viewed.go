package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/tomasz-tomczyk/crit/internal/diff"
	"github.com/tomasz-tomczyk/crit/internal/vcs"
)

// maxViewedTextBytes is the largest text saved with a viewed mark.
const maxViewedTextBytes = 2 << 20

var fileHashRE = regexp.MustCompile(`^sha256:([0-9a-f]{64})$`)

// ViewedFile is the reviewer's viewed mark for one path. Viewed false records
// an explicit untick, which is different from no entry at all: only an
// explicit untick may clear the mark on the forge.
type ViewedFile struct {
	Viewed bool `json:"viewed"`
	// Auto marks a file ticked by auto_viewed_patterns rather than by the
	// reviewer. Such files are hidden from view, not reviewed, so they are
	// never pushed.
	Auto bool `json:"auto,omitempty"`
	// FileHash is the content the mark applies to, when the file was loaded.
	FileHash string `json:"file_hash,omitempty"`
	// HeadSHA and ChangeNumber pin the mark to the PR revision it was made
	// on. Both are empty outside a PR's own diff, and such marks stay local.
	HeadSHA      string `json:"head_sha,omitempty"`
	ChangeNumber int    `json:"change_number,omitempty"`
}

// ViewedUpdate is one mark sent by the review page. HeadSHA is the revision
// the page was showing, which can trail the focus for a moment after it moves.
type ViewedUpdate struct {
	Path     string `json:"path"`
	Viewed   bool   `json:"viewed"`
	Auto     bool   `json:"auto"`
	FileHash string `json:"file_hash"`
	HeadSHA  string `json:"head_sha"`
	// Content is the text the page was showing. Nil means it sent none,
	// which an empty file is not.
	Content *string `json:"content,omitempty"`
	// Scope is the diff scope the page was showing.
	Scope string `json:"scope,omitempty"`
}

// viewedFocusRef returns the PR revision a mark made in f applies to. A
// full-stack diff spans more than the PR, so a mark made there says nothing
// about the PR's own changes.
func viewedFocusRef(f Focus) (headSHA string, changeNumber int) {
	if f.Kind != FocusRange || f.ChangeNumber == 0 || f.DiffScope == DiffScopeFullStack {
		return "", 0
	}
	return f.HeadSHA, f.ChangeNumber
}

// ViewedChangeKey names the ChangeViewedFiles bucket for marks made in f, or
// "" for views whose marks live in ViewedFiles. It is the same change
// identity comments are stamped with, so marks follow the layer and the
// repository, not just the number.
func ViewedChangeKey(f Focus) string {
	if _, n := viewedFocusRef(f); n == 0 {
		return ""
	}
	return focusKeyFor(f)
}

// isLegacyPRMark reports a mark saved in ViewedFiles while it still held PR
// marks too. It records the PR number and head, but not the repository.
func isLegacyPRMark(mark ViewedFile) bool {
	return mark.HeadSHA != "" || mark.ChangeNumber != 0
}

// adoptLegacyViewed moves the legacy PR marks that f can vouch for into its
// bucket: a mark made on f's own PR number at f's exact head commit belongs
// to this PR. Other legacy marks stay where they are, out of every view and
// never pushed, until their own PR and head come into focus.
func adoptLegacyViewed(cj *CritJSON, f Focus) {
	key := ViewedChangeKey(f)
	head, number := viewedFocusRef(f)
	if key == "" || head == "" {
		return
	}
	for path, mark := range cj.ViewedFiles {
		if mark.ChangeNumber != number || mark.HeadSHA != head {
			continue
		}
		bucket := viewedBucket(cj, key, true)
		if _, exists := bucket[path]; !exists {
			bucket[path] = mark
		}
		delete(cj.ViewedFiles, path)
	}
}

// viewedBucket returns the marks for key, creating the map when create is
// set.
func viewedBucket(cj *CritJSON, key string, create bool) map[string]ViewedFile {
	if key == "" {
		if cj.ViewedFiles == nil && create {
			cj.ViewedFiles = make(map[string]ViewedFile)
		}
		return cj.ViewedFiles
	}
	if cj.ChangeViewedFiles[key] == nil && create {
		if cj.ChangeViewedFiles == nil {
			cj.ChangeViewedFiles = make(map[string]map[string]ViewedFile)
		}
		cj.ChangeViewedFiles[key] = make(map[string]ViewedFile)
	}
	return cj.ChangeViewedFiles[key]
}

// ViewedFiles returns the marks saved in the review file for the current
// focus. They live only on disk: buildCritJSON starts from the disk copy, so
// a daemon write keeps what `crit pull --viewed` saved without merging it
// into memory.
func (s *Session) ViewedFiles() (map[string]ViewedFile, error) {
	critPath := s.critJSONPath()
	if critPath == "" {
		return nil, nil
	}
	data, err := ReadFileShared(ReviewPathsFor(critPath).Review)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var cj CritJSON
	if err := json.Unmarshal(data, &cj); err != nil {
		return nil, fmt.Errorf("invalid review file: %w", err)
	}
	s.mu.RLock()
	focus := s.Focus
	s.mu.RUnlock()
	adoptLegacyViewed(&cj, focus)
	key := ViewedChangeKey(focus)
	if key != "" {
		return viewedBucket(&cj, key, false), nil
	}
	marks := make(map[string]ViewedFile, len(cj.ViewedFiles))
	for path, mark := range cj.ViewedFiles {
		if !isLegacyPRMark(mark) {
			marks[path] = mark
		}
	}
	return marks, nil
}

// SetViewedFiles saves marks in the same transaction as the session's pending
// state, under the current focus's change and pinned to its head.
func (s *Session) SetViewedFiles(updates []ViewedUpdate) error {
	critPath := s.critJSONPath()
	if critPath == "" || len(updates) == 0 {
		return nil
	}
	s.mu.RLock()
	focus := s.Focus
	s.mu.RUnlock()
	headSHA, changeNumber := viewedFocusRef(focus)
	key := ViewedChangeKey(focus)

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	// Acknowledge a deleted review before the lock recreates its folder, or
	// writeReviewFile would see the deletion and drop this mark.
	s.handleExternalDeletion(critPath)
	return WithReviewWriteLock(critPath, func() error {
		for _, u := range updates {
			if s.hidesUncommittedEdits(focus, u) {
				continue
			}
			if err := saveViewedText(critPath, u); err != nil {
				fmt.Fprintf(os.Stderr, "Warning: could not save the viewed text of %s: %v\n", u.Path, err)
			}
		}
		return s.writeReviewFile(critPath, func(cj *CritJSON) {
			adoptLegacyViewed(cj, focus)
			marks := viewedBucket(cj, key, true)
			for _, u := range updates {
				mark := ViewedFile{Viewed: u.Viewed, Auto: u.Auto && u.Viewed, FileHash: u.FileHash}
				// A mark made on any other revision stays unpinned: pinning
				// it to this head would claim a version nobody saw.
				if key != "" && u.HeadSHA == headSHA {
					mark.HeadSHA, mark.ChangeNumber = headSHA, changeNumber
				}
				marks[u.Path] = mark
			}
		})
	})
}

// viewedTextPath returns where the text with this file hash is saved, or ""
// for anything but a SHA-256 hash: review.json is editable from outside, so a
// hash in it must not reach other paths.
func viewedTextPath(critPath, hash string) string {
	m := fileHashRE.FindStringSubmatch(hash)
	if m == nil {
		return ""
	}
	return filepath.Join(ReviewPathsFor(critPath).Viewed, m[1])
}

// hidesUncommittedEdits reports that the page showed the working tree's text
// with a diff that leaves out its uncommitted edits. Git's branch scope ends
// at HEAD; the other backends' covers the working copy, and a range focus has
// no scopes.
func (s *Session) hidesUncommittedEdits(focus Focus, u ViewedUpdate) bool {
	if u.Scope != "branch" || u.Content == nil || focus.Kind == FocusRange || s.VCS == nil || s.VCS.Name() != "git" {
		return false
	}
	committed, err := s.VCS.ReadFileAtSHA("HEAD", u.Path, s.RepoRoot)
	return err != nil || string(committed) != *u.Content
}

// saveViewedText saves the text of an explicit tick under its hash. A text
// that does not match the hash is not the version the mark names (another
// diff scope, or bytes that are not valid UTF-8), so it is skipped.
func saveViewedText(critPath string, u ViewedUpdate) error {
	if u.Content == nil || !u.Viewed || u.Auto || len(*u.Content) > maxViewedTextBytes {
		return nil
	}
	data := []byte(*u.Content)
	target := viewedTextPath(critPath, u.FileHash)
	if target == "" || fileHash(data) != u.FileHash {
		return nil
	}
	return AtomicWriteFile(target, data, 0o600)
}

// SinceViewedDiff returns the changes made to path since the reviewer ticked
// it viewed, and the hash of the current text they lead to. ok is false when
// there is nothing to compare: no explicit tick, no saved text, or no current
// file.
func (s *Session) SinceViewedDiff(path string) (result map[string]any, ok bool, err error) {
	marks, err := s.ViewedFiles()
	if err != nil {
		return nil, false, err
	}
	mark := marks[path]
	textPath := viewedTextPath(s.critJSONPath(), mark.FileHash)
	if !mark.Viewed || mark.Auto || textPath == "" {
		return nil, false, nil
	}
	viewed, err := os.ReadFile(textPath)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	content, hash := s.currentText(path)
	if hash == "" {
		return nil, false, nil
	}
	// The final newline would otherwise count as one more, empty line.
	entries := diff.ComputeLineDiff(strings.TrimSuffix(string(viewed), "\n"), strings.TrimSuffix(content, "\n"))
	hunks := diff.DiffEntriesToHunks(entries)
	if hunks == nil {
		hunks = []diff.DiffHunk{}
	}
	return map[string]any{"hunks": hunks, "file_hash": hash}, true, nil
}

// currentText returns the text the page was last given for path and its hash,
// which is "" when there is none. A session file is not re-read from disk:
// the page may not have the newer version yet.
func (s *Session) currentText(path string) (content, hash string) {
	if f := s.FileByPath(path); f != nil {
		s.mu.RLock()
		repoRoot := s.RepoRoot
		s.mu.RUnlock()
		return s.liveFileContent(path, f, vcs.FileChange{}, repoRoot)
	}
	live, _ := s.liveAllFileDiff(path, false)
	content, _ = live["content"].(string)
	hash, _ = live["file_hash"].(string)
	return content, hash
}

// pushableViewedReview returns a review holding only the marks `crit push
// --viewed` could still send, or nil if there are none. Approval removes the
// review, and finishing is the natural moment before that push, so these
// marks outlive it. Comments and rounds do not.
func pushableViewedReview(reviewPath string) *CritJSON {
	data, err := ReadFileShared(ReviewPathsFor(reviewPath).Review)
	if err != nil {
		return nil
	}
	var cj CritJSON
	if json.Unmarshal(data, &cj) != nil {
		return nil
	}
	changes := make(map[string]map[string]ViewedFile)
	for key, bucket := range cj.ChangeViewedFiles {
		for path, mark := range bucket {
			if mark.Auto || mark.HeadSHA == "" {
				continue
			}
			if changes[key] == nil {
				changes[key] = make(map[string]ViewedFile)
			}
			changes[key][path] = mark
		}
	}
	if len(changes) == 0 {
		return nil
	}
	return &CritJSON{
		Branch:            cj.Branch,
		BaseRef:           cj.BaseRef,
		UpdatedAt:         cj.UpdatedAt,
		ReviewRound:       1,
		CliArgs:           cj.CliArgs,
		CWD:               cj.CWD,
		ActiveDiffScope:   cj.ActiveDiffScope,
		Files:             map[string]CritJSONFile{},
		ChangeViewedFiles: changes,
	}
}
