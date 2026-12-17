package session

import (
	"bytes"
	"path/filepath"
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
		got, ok := sess.FileBlob(tc.path, tc.side)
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
