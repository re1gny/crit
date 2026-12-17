package session

import (
	"bytes"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var (
	pngBase   = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDRbase")
	pngBranch = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDRbranch")
)

func newBinaryRepo(t *testing.T) string {
	t.Helper()
	dir := initTestRepo(t)
	setHome(t, t.TempDir())
	writeFile(t, filepath.Join(dir, "logo.png"), string(pngBase))
	writeFile(t, filepath.Join(dir, "gone.woff2"), "\x00font")
	gitT(t, dir, "add", "-A")
	gitT(t, dir, "commit", "-m", "add binaries")
	gitT(t, dir, "checkout", "-b", "feature")
	writeFile(t, filepath.Join(dir, "logo.png"), string(pngBranch))
	writeFile(t, filepath.Join(dir, "new.png"), string(pngBranch))
	writeFile(t, filepath.Join(dir, "icon.svg"), "<svg xmlns=\"http://www.w3.org/2000/svg\"/>\n")
	gitT(t, dir, "rm", "-q", "gone.woff2")
	gitT(t, dir, "add", "-A")
	gitT(t, dir, "commit", "-m", "change binaries")
	return dir
}

func TestGitSession_ListsBinaryFiles(t *testing.T) {
	dir := newBinaryRepo(t)
	chdirForTest(t, dir)
	sess := startAllScopeSession(t)

	want := map[string]string{
		"logo.png":   "image",
		"new.png":    "image",
		"icon.svg":   "code",
		"gone.woff2": "binary",
	}
	for path, fileType := range want {
		f := sess.FileByPath(path)
		if f == nil {
			t.Errorf("%s is not in the session", path)
			continue
		}
		if f.FileType != fileType {
			t.Errorf("%s file_type = %q, want %q", path, f.FileType, fileType)
		}
	}
}

func TestFileBlob_GitSides(t *testing.T) {
	dir := newBinaryRepo(t)
	chdirForTest(t, dir)
	sess := startAllScopeSession(t)

	tests := []struct {
		path, side string
		want       []byte
		ok         bool
	}{
		{"logo.png", "old", pngBase, true},
		{"logo.png", "new", pngBranch, true},
		{"new.png", "old", nil, false},
		{"new.png", "new", pngBranch, true},
		{"gone.woff2", "old", []byte("\x00font"), true},
		{"gone.woff2", "new", nil, false},
		{"missing.png", "new", nil, false},
	}
	for _, tc := range tests {
		got, ok := sess.FileBlob(tc.path, tc.side, "", "")
		if ok != tc.ok {
			t.Errorf("FileBlob(%s, %s) ok = %v, want %v", tc.path, tc.side, ok, tc.ok)
			continue
		}
		if ok && !bytes.Equal(got, tc.want) {
			t.Errorf("FileBlob(%s, %s) = %q, want %q", tc.path, tc.side, got, tc.want)
		}
	}
}

func TestBinaryFile_SnapshotsHaveNoText(t *testing.T) {
	dir := newBinaryRepo(t)
	chdirForTest(t, dir)
	sess := startAllScopeSession(t)

	snap, ok := sess.GetFileSnapshot("new.png")
	if !ok {
		t.Fatal("GetFileSnapshot(new.png) not found")
	}
	if snap["content"] != "" {
		t.Errorf("content = %q, want empty", snap["content"])
	}
	for _, scope := range []string{"", "all"} {
		diffSnap, ok := sess.GetFileDiffSnapshotScoped("new.png", scope, "", false)
		if !ok {
			t.Fatalf("GetFileDiffSnapshotScoped(new.png, %q) not found", scope)
		}
		if _, has := diffSnap["content"]; has {
			t.Errorf("scope %q: diff snapshot carries content", scope)
		}
		if _, has := diffSnap["previous_content"]; has {
			t.Errorf("scope %q: diff snapshot carries previous_content", scope)
		}
	}
	for _, fi := range sess.GetSessionInfo().Files {
		if fi.Path == "new.png" && (fi.Additions != 0 || fi.Deletions != 0) {
			t.Errorf("new.png stats = +%d -%d, want +0 -0", fi.Additions, fi.Deletions)
		}
	}
	for _, sf := range sess.LoadShareFilesFromDisk() {
		if sf.Path == "new.png" || sf.Path == "logo.png" {
			t.Errorf("share payload includes %s", sf.Path)
		}
	}
}

func TestFileBlob_StagedAndCommitSides(t *testing.T) {
	dir := newBinaryRepo(t)
	chdirForTest(t, dir)
	head := strings.TrimSpace(gitT(t, dir, "rev-parse", "HEAD"))
	pngStaged := []byte("\x89PNG\r\n\x1a\n\x00staged")
	writeFile(t, filepath.Join(dir, "logo.png"), string(pngStaged))
	gitT(t, dir, "add", "logo.png")
	sess := startAllScopeSession(t)

	tests := []struct {
		scope, commit, side string
		want                []byte
	}{
		{"staged", "", "old", pngBranch},
		{"staged", "", "new", pngStaged},
		{"", head, "old", pngBase},
		{"", head, "new", pngBranch},
	}
	for _, tc := range tests {
		got, ok := sess.FileBlob("logo.png", tc.side, tc.scope, tc.commit)
		if !ok || !bytes.Equal(got, tc.want) {
			t.Errorf("FileBlob(logo.png, %s, scope %q, commit %q) = %q, %v; want %q", tc.side, tc.scope, tc.commit, got, ok, tc.want)
		}
	}
}

func TestBinaryFile_NoLineStats(t *testing.T) {
	dir := newBinaryRepo(t)
	writeFile(t, filepath.Join(dir, "loose.png"), string(pngBranch)+"\n\n\n")
	chdirForTest(t, dir)
	sess := startAllScopeSession(t)

	for _, scope := range []string{"branch", "all"} {
		for _, fi := range sess.GetSessionInfoScoped(scope, "").Files {
			if isBinaryPath(fi.Path) && (fi.Additions != 0 || fi.Deletions != 0) {
				t.Errorf("scope %s: %s stats = +%d -%d, want +0 -0", scope, fi.Path, fi.Additions, fi.Deletions)
			}
		}
	}
	for _, f := range sess.StoryScope(nil).Files {
		if f.Path == "new.png" && len(f.Hunks) != 0 {
			t.Errorf("story scope gives new.png %d hunks, want none", len(f.Hunks))
		}
	}
}

func TestBinaryFile_LazyUntrackedHasNoLineStats(t *testing.T) {
	dir := newBinaryRepo(t)
	for i := 0; i <= lazyFileThreshold; i++ {
		writeFile(t, filepath.Join(dir, fmt.Sprintf("f%02d.txt", i)), "text\n")
	}
	gitT(t, dir, "add", "-A")
	gitT(t, dir, "commit", "-m", "many files")
	writeFile(t, filepath.Join(dir, "loose.png"), string(pngBranch)+"\n\n\n")
	chdirForTest(t, dir)
	sess := startAllScopeSession(t)

	listings := map[string][]SessionFileInfo{
		"session":   sess.GetSessionInfo().Files,
		"scope all": sess.GetSessionInfoScoped("all", "").Files,
	}
	for name, files := range listings {
		i := slices.IndexFunc(files, func(fi SessionFileInfo) bool { return fi.Path == "loose.png" })
		if i < 0 {
			t.Fatalf("%s: loose.png is not listed", name)
		}
		if fi := files[i]; !fi.Lazy || fi.Additions != 0 {
			t.Errorf("%s: loose.png lazy = %v, additions = %d; want lazy with no additions", name, fi.Lazy, fi.Additions)
		}
	}
}

func TestCaptureRoundSnapshot_BinaryKeepsNoContent(t *testing.T) {
	s := &Session{
		Mode: "files",
		Files: []*FileEntry{
			{Path: "plan.md", Status: "added", FileType: "markdown", Content: "# Plan\n"},
			{Path: "mock.png", Status: "added", FileType: "image", Content: string(pngBase)},
		},
	}
	s.captureRoundSnapshot(1)
	if rs, _ := s.roundSnapshotForFile("plan.md", 1); rs.Content != "# Plan\n" {
		t.Errorf("plan.md snapshot content = %q", rs.Content)
	}
	if rs, ok := s.roundSnapshotForFile("mock.png", 1); !ok || rs.Content != "" {
		t.Errorf("mock.png snapshot = %q, %v; want an empty snapshot", rs.Content, ok)
	}
}

func TestWalkDirectory_ListsSVGButNotImages(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "icon.svg"), "<svg/>\n")
	writeFile(t, filepath.Join(dir, "logo.png"), string(pngBase))
	writeFile(t, filepath.Join(dir, "plan.md"), "# Plan\n")
	got := walkDirectory(dir, nil)
	for i := range got {
		got[i] = filepath.Base(got[i])
	}
	if want := []string{"icon.svg", "plan.md"}; !slices.Equal(got, want) {
		t.Errorf("walkDirectory = %v, want %v", got, want)
	}
}

func TestFileBlob_PathOutsideRepo(t *testing.T) {
	dir := newBinaryRepo(t)
	writeFile(t, filepath.Join(dir, "..", "outside.png"), string(pngBase))
	chdirForTest(t, dir)
	sess := startAllScopeSession(t)

	for _, path := range []string{"../outside.png", filepath.Join(filepath.Dir(dir), "outside.png")} {
		if got, ok := sess.FileBlob(path, "new", "unstaged", ""); ok {
			t.Errorf("FileBlob(%q, new, unstaged) = %q, want not found", path, got)
		}
	}
}
