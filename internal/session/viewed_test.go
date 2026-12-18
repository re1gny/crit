package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tomasz-tomczyk/crit/internal/diff"
	"github.com/tomasz-tomczyk/crit/internal/vcs"
)

func viewedTestSession(t *testing.T) *Session {
	t.Helper()
	s := newTestSession(t)
	s.OutputDir = t.TempDir()
	return s
}

func TestSetViewedFiles_CreatesReviewWithoutComments(t *testing.T) {
	s := viewedTestSession(t)
	if err := s.SetViewedFiles([]ViewedUpdate{{Path: "main.go", Viewed: true, FileHash: "sha256:a"}}); err != nil {
		t.Fatal(err)
	}
	got, err := s.ViewedFiles()
	if err != nil {
		t.Fatal(err)
	}
	if !got["main.go"].Viewed || got["main.go"].FileHash != "sha256:a" {
		t.Fatalf("mark not saved: %+v", got)
	}
}

func TestViewedFiles_SurviveDaemonWrites(t *testing.T) {
	s := viewedTestSession(t)
	if err := s.SetViewedFiles([]ViewedUpdate{{Path: "main.go", Viewed: true}}); err != nil {
		t.Fatal(err)
	}
	// An ordinary write with no comments must neither drop the mark nor
	// remove the review as empty.
	if err := s.SyncWriteFiles(); err != nil {
		t.Fatal(err)
	}
	got, err := s.ViewedFiles()
	if err != nil {
		t.Fatal(err)
	}
	if !got["main.go"].Viewed {
		t.Fatalf("mark lost by a daemon write: %+v", got)
	}
}

func TestViewedFiles_KeepExternalWrite(t *testing.T) {
	s := viewedTestSession(t)
	if err := s.SetViewedFiles([]ViewedUpdate{{Path: "main.go", Viewed: true}}); err != nil {
		t.Fatal(err)
	}
	// What `crit pull --viewed` does from another process.
	review := ReviewPathsFor(s.critJSONPath()).Review
	data, err := os.ReadFile(review)
	if err != nil {
		t.Fatal(err)
	}
	var cj CritJSON
	if err := json.Unmarshal(data, &cj); err != nil {
		t.Fatal(err)
	}
	cj.ViewedFiles["plan.md"] = ViewedFile{Viewed: true, FileHash: "sha256:p"}
	cj.ChangeViewedFiles = map[string]map[string]ViewedFile{"pr:7": {"x.go": {Viewed: true, HeadSHA: "abc", ChangeNumber: 7}}}
	if err := SaveCritJSON(s.critJSONPath(), cj); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncWriteFiles(); err != nil {
		t.Fatal(err)
	}
	got, err := s.ViewedFiles()
	if err != nil {
		t.Fatal(err)
	}
	if got["plan.md"].FileHash != "sha256:p" || !got["main.go"].Viewed {
		t.Fatalf("external mark lost: %+v", got)
	}
	s.Focus = Focus{Kind: FocusRange, ChangeNumber: 7, HeadSHA: "abc"}
	if got, _ := s.ViewedFiles(); got["x.go"].HeadSHA != "abc" {
		t.Fatalf("external PR mark lost: %+v", got)
	}
}

func TestViewedFiles_NoReviewFile(t *testing.T) {
	s := viewedTestSession(t)
	got, err := s.ViewedFiles()
	if err != nil || len(got) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, statErr := os.Stat(ReviewPathsFor(s.critJSONPath()).Review); !os.IsNotExist(statErr) {
		t.Fatalf("reading must not create a review: %v", statErr)
	}
}

func TestSetViewedFiles_PinsToFocus(t *testing.T) {
	tests := []struct {
		name       string
		focus      Focus
		wantHead   string
		wantChange int
	}{
		{"pr layer", Focus{Kind: FocusRange, ChangeNumber: 7, HeadSHA: "abc", DiffScope: DiffScopeLayer}, "abc", 7},
		{"pr without scope", Focus{Kind: FocusRange, ChangeNumber: 7, HeadSHA: "abc"}, "abc", 7},
		{"full stack", Focus{Kind: FocusRange, ChangeNumber: 7, HeadSHA: "abc", DiffScope: DiffScopeFullStack}, "", 0},
		{"plain range", Focus{Kind: FocusRange, HeadSHA: "abc"}, "", 0},
		{"working tree", Focus{}, "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := viewedTestSession(t)
			s.Focus = tt.focus
			if err := s.SetViewedFiles([]ViewedUpdate{{Path: "main.go", Viewed: true, HeadSHA: tt.wantHead}}); err != nil {
				t.Fatal(err)
			}
			got, err := s.ViewedFiles()
			if err != nil {
				t.Fatal(err)
			}
			if e := got["main.go"]; e.HeadSHA != tt.wantHead || e.ChangeNumber != tt.wantChange {
				t.Fatalf("got %+v", e)
			}
		})
	}
}

func TestSetViewedFiles_SamePathInDifferentLayers(t *testing.T) {
	s := viewedTestSession(t)
	layer7 := Focus{Kind: FocusRange, ChangeNumber: 7, HeadSHA: "h7", DiffScope: DiffScopeLayer, IsStacked: true}
	layer8 := Focus{Kind: FocusRange, ChangeNumber: 8, HeadSHA: "h8", DiffScope: DiffScopeLayer, IsStacked: true}

	s.Focus = layer7
	if err := s.SetViewedFiles([]ViewedUpdate{{Path: "main.go", Viewed: true, HeadSHA: "h7"}}); err != nil {
		t.Fatal(err)
	}
	s.Focus = layer8
	if got, _ := s.ViewedFiles(); len(got) != 0 {
		t.Fatalf("layer 8 shows layer 7's marks: %+v", got)
	}
	if err := s.SetViewedFiles([]ViewedUpdate{{Path: "main.go", Viewed: false, HeadSHA: "h8"}}); err != nil {
		t.Fatal(err)
	}

	s.Focus = layer7
	got, err := s.ViewedFiles()
	if err != nil {
		t.Fatal(err)
	}
	if e := got["main.go"]; !e.Viewed || e.HeadSHA != "h7" || e.ChangeNumber != 7 {
		t.Fatalf("layer 8's untick overwrote layer 7's mark: %+v", e)
	}
	s.Focus = layer8
	if e := mustViewed(t, s)["main.go"]; e.Viewed || e.HeadSHA != "h8" || e.ChangeNumber != 8 {
		t.Fatalf("layer 8 mark: %+v", e)
	}
	s.Focus = Focus{}
	if got := mustViewed(t, s); len(got) != 0 {
		t.Fatalf("working tree shows PR marks: %+v", got)
	}
}

func TestSetViewedFiles_SameNumberInDifferentRepositories(t *testing.T) {
	s := viewedTestSession(t)
	s.Focus = Focus{Kind: FocusRange, ChangeNumber: 7, HeadSHA: "a", RemoteBaseProject: "acme/widget"}
	if err := s.SetViewedFiles([]ViewedUpdate{{Path: "main.go", Viewed: true, HeadSHA: "a"}}); err != nil {
		t.Fatal(err)
	}
	s.Focus = Focus{Kind: FocusRange, ChangeNumber: 7, HeadSHA: "b", RemoteBaseProject: "other/thing"}
	if got := mustViewed(t, s); len(got) != 0 {
		t.Fatalf("another repository's PR 7 shows these marks: %+v", got)
	}
	data, err := os.ReadFile(ReviewPathsFor(s.critJSONPath()).Review)
	if err != nil {
		t.Fatal(err)
	}
	var cj CritJSON
	if err := json.Unmarshal(data, &cj); err != nil {
		t.Fatal(err)
	}
	if !cj.ChangeViewedFiles["pr:acme/widget#7"]["main.go"].Viewed {
		t.Fatalf("mark not keyed by repository: %+v", cj.ChangeViewedFiles)
	}
}

func TestViewedFiles_LegacyPinnedMarks(t *testing.T) {
	s := viewedTestSession(t)
	// A review written before marks were keyed by change: each PR mark knows
	// its PR number and head commit, but not its repository.
	legacy := CritJSON{ReviewRound: 1, Files: map[string]CritJSONFile{}, ViewedFiles: map[string]ViewedFile{
		"main.go":  {Viewed: true, FileHash: "sha256:a", HeadSHA: "h7", ChangeNumber: 7},
		"other.go": {Viewed: true, HeadSHA: "h8", ChangeNumber: 8},
		"old.go":   {Viewed: true, HeadSHA: "stale", ChangeNumber: 7},
		"local.go": {Viewed: true},
	}}
	if err := SaveCritJSON(s.critJSONPath(), legacy); err != nil {
		t.Fatal(err)
	}

	// Outside a PR only the local mark shows.
	if got := mustViewed(t, s); len(got) != 1 || !got["local.go"].Viewed {
		t.Fatalf("working tree: %+v", got)
	}

	// PR 7 at h7 vouches for the mark made on exactly that revision.
	s.Focus = Focus{Kind: FocusRange, ChangeNumber: 7, HeadSHA: "h7"}
	got := mustViewed(t, s)
	if e := got["main.go"]; !e.Viewed || e.HeadSHA != "h7" || e.FileHash != "sha256:a" || len(got) != 1 {
		t.Fatalf("PR 7 view: %+v", got)
	}
	if pushableViewedReview(s.critJSONPath()) != nil {
		t.Fatal("reading must not write the adoption")
	}

	// Writing in that focus saves the adoption, which makes the mark pushable.
	if err := s.SetViewedFiles([]ViewedUpdate{{Path: "new.go", Viewed: true, HeadSHA: "h7"}}); err != nil {
		t.Fatal(err)
	}
	pushable := pushableViewedReview(s.critJSONPath())
	if pushable == nil || !pushable.ChangeViewedFiles["pr:7"]["main.go"].Viewed {
		t.Fatalf("adopted mark not pushable: %+v", pushable)
	}
	if _, kept := pushable.ChangeViewedFiles["pr:7"]["old.go"]; kept {
		t.Fatal("a legacy mark on another revision must not be adopted")
	}

	// PR 8 still finds its own mark later.
	s.Focus = Focus{Kind: FocusRange, ChangeNumber: 8, HeadSHA: "h8"}
	if !mustViewed(t, s)["other.go"].Viewed {
		t.Fatal("PR 8's legacy mark was lost")
	}
}

func mustViewed(t *testing.T, s *Session) map[string]ViewedFile {
	t.Helper()
	got, err := s.ViewedFiles()
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestSetViewedFiles_UntickIsRecordedAndClearsAuto(t *testing.T) {
	s := viewedTestSession(t)
	if err := s.SetViewedFiles([]ViewedUpdate{{Path: "main.go", Viewed: true, Auto: true}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetViewedFiles([]ViewedUpdate{{Path: "main.go", Viewed: false, Auto: true}}); err != nil {
		t.Fatal(err)
	}
	got, err := s.ViewedFiles()
	if err != nil {
		t.Fatal(err)
	}
	e, ok := got["main.go"]
	if !ok || e.Viewed || e.Auto {
		t.Fatalf("got %+v, present=%v", e, ok)
	}
}

func TestMergeCritJSON3_KeepsViewedFilesFromOtherWriter(t *testing.T) {
	base := CritJSON{Files: map[string]CritJSONFile{}}
	mine := CloneCritJSON(base)
	theirs := CloneCritJSON(base)
	theirs.ViewedFiles = map[string]ViewedFile{"main.go": {Viewed: true}}
	merged, err := mergeCritJSON3(base, mine, theirs)
	if err != nil {
		t.Fatal(err)
	}
	if !merged.ViewedFiles["main.go"].Viewed {
		t.Fatalf("a forge push must not drop marks saved meanwhile: %+v", merged.ViewedFiles)
	}
}

func TestSetViewedFiles_OtherRevisionStaysLocal(t *testing.T) {
	s := viewedTestSession(t)
	s.Focus = Focus{Kind: FocusRange, ChangeNumber: 7, HeadSHA: "new"}
	// The page still shows the old head: the focus moved before its reload.
	if err := s.SetViewedFiles([]ViewedUpdate{{Path: "main.go", Viewed: true, HeadSHA: "old"}}); err != nil {
		t.Fatal(err)
	}
	got, err := s.ViewedFiles()
	if err != nil {
		t.Fatal(err)
	}
	if e := got["main.go"]; !e.Viewed || e.HeadSHA != "" || e.ChangeNumber != 0 {
		t.Fatalf("a mark on another revision must not be pinned to the focus: %+v", e)
	}
}

func TestSetViewedFiles_AfterExternalDeletion(t *testing.T) {
	s := viewedTestSession(t)
	if err := s.SetViewedFiles([]ViewedUpdate{{Path: "main.go", Viewed: true}}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(ReviewPathsFor(s.critJSONPath()).Review); err != nil {
		t.Fatal(err)
	}
	if err := s.SetViewedFiles([]ViewedUpdate{{Path: "plan.md", Viewed: true}}); err != nil {
		t.Fatal(err)
	}
	got, err := s.ViewedFiles()
	if err != nil {
		t.Fatal(err)
	}
	if !got["plan.md"].Viewed {
		t.Fatalf("mark dropped after the review was deleted: %+v", got)
	}
}

func TestCleanupOnApproval_KeepsPushableMarksOnly(t *testing.T) {
	identity := filepath.Join(t.TempDir(), "review")
	cj := CritJSON{
		Branch:      "feature",
		ReviewRound: 3,
		ShareURL:    "https://crit.example/r/abc",
		Files: map[string]CritJSONFile{"a.go": {Status: "modified", Comments: []Comment{{
			ID: "c1", Body: "done", Resolved: true,
		}}}},
		ViewedFiles: map[string]ViewedFile{"local.go": {Viewed: true}},
		ChangeViewedFiles: map[string]map[string]ViewedFile{
			"pr:7": {
				"pinned.go":   {Viewed: true, HeadSHA: "head", ChangeNumber: 7},
				"untick.go":   {Viewed: false, HeadSHA: "head", ChangeNumber: 7},
				"auto.go":     {Viewed: true, Auto: true, HeadSHA: "head", ChangeNumber: 7},
				"unpinned.go": {Viewed: true},
			},
			"pr:8": {"auto.go": {Viewed: true, Auto: true, HeadSHA: "head", ChangeNumber: 8}},
		},
	}
	if err := SaveCritJSON(identity, cj); err != nil {
		t.Fatal(err)
	}
	snapshots := ReviewPathsFor(identity).Snapshots
	if err := os.WriteFile(snapshots, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	cleanupOnApproval(true, identity, true)

	data, err := os.ReadFile(ReviewPathsFor(identity).Review)
	if err != nil {
		t.Fatalf("pushable marks must outlive approval: %v", err)
	}
	var got CritJSON
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	marks := got.ChangeViewedFiles["pr:7"]
	if len(got.ChangeViewedFiles) != 1 || len(marks) != 2 || !marks["pinned.go"].Viewed || len(got.ViewedFiles) != 0 {
		t.Fatalf("marks: %+v / %+v", got.ChangeViewedFiles, got.ViewedFiles)
	}
	if _, kept := marks["untick.go"]; !kept {
		t.Fatal("an untick is pushable too")
	}
	if len(got.Files) != 0 || got.ShareURL != "" || got.ReviewRound != 1 || got.Branch != "feature" {
		t.Fatalf("approval must still clear the review: %+v", got)
	}
	if _, err := os.Stat(snapshots); !os.IsNotExist(err) {
		t.Fatalf("approval must still clear round snapshots: %v", err)
	}
}

func TestCleanupOnApproval_RemovesReviewWithoutPushableMarks(t *testing.T) {
	identity := filepath.Join(t.TempDir(), "review")
	cj := CritJSON{Files: map[string]CritJSONFile{},
		ViewedFiles: map[string]ViewedFile{
			"local.go":  {Viewed: true},
			"legacy.go": {Viewed: true, HeadSHA: "head", ChangeNumber: 7},
		},
		ChangeViewedFiles: map[string]map[string]ViewedFile{
			"pr:7": {"auto.go": {Viewed: true, Auto: true, HeadSHA: "head", ChangeNumber: 7}},
		},
	}
	if err := SaveCritJSON(identity, cj); err != nil {
		t.Fatal(err)
	}
	cleanupOnApproval(true, identity, true)
	if _, err := os.Stat(identity); !os.IsNotExist(err) {
		t.Fatalf("review should be gone: %v", err)
	}
}

func viewedWith(path, text string) ViewedUpdate {
	return ViewedUpdate{Path: path, Viewed: true, FileHash: fileHash([]byte(text)), Content: &text}
}

// setSessionContent puts text in the session the way a reload does.
func setSessionContent(s *Session, path, text string) {
	f := s.FileByPath(path)
	f.Content, f.FileHash = text, fileHash([]byte(text))
}

func savedViewedTexts(t *testing.T, s *Session) map[string]string {
	t.Helper()
	dir := ReviewPathsFor(s.critJSONPath()).Viewed
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	texts := make(map[string]string)
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		texts[e.Name()] = string(data)
	}
	return texts
}

func TestSetViewedFiles_ViewedText(t *testing.T) {
	const shown = "package main\n\nfunc shown() {}\n"
	with := func(change func(*ViewedUpdate)) ViewedUpdate {
		u := viewedWith("main.go", shown)
		change(&u)
		return u
	}
	tests := []struct {
		name   string
		update ViewedUpdate
		saved  bool
	}{
		{"matching hash", viewedWith("main.go", shown), true},
		{"empty file", viewedWith("main.go", ""), true},
		{"at the size limit", viewedWith("main.go", strings.Repeat("a", maxViewedTextBytes)), true},
		{"over the size limit", viewedWith("main.go", strings.Repeat("a", maxViewedTextBytes+1)), false},
		{"hash of another text", with(func(u *ViewedUpdate) { u.FileHash = fileHash([]byte("other")) }), false},
		{"no text", with(func(u *ViewedUpdate) { u.Content = nil }), false},
		{"auto mark", with(func(u *ViewedUpdate) { u.Auto = true }), false},
		{"untick", with(func(u *ViewedUpdate) { u.Viewed = false }), false},
		{"replaced invalid bytes", with(func(u *ViewedUpdate) {
			u.FileHash = fileHash([]byte("caf\xe9\n"))
			text := "caf\uFFFD\n"
			u.Content = &text
		}), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := viewedTestSession(t)
			setSessionContent(s, "main.go", "package main\n\nfunc newer() {}\n")
			if err := s.SetViewedFiles([]ViewedUpdate{tt.update}); err != nil {
				t.Fatal(err)
			}
			want := map[string]string{}
			if tt.saved {
				want[strings.TrimPrefix(tt.update.FileHash, "sha256:")] = *tt.update.Content
			}
			if got := savedViewedTexts(t, s); !reflect.DeepEqual(got, want) {
				t.Fatalf("saved %d texts, want %d", len(got), len(want))
			}
			mark := mustViewed(t, s)["main.go"]
			if mark.Viewed != tt.update.Viewed || mark.FileHash != tt.update.FileHash {
				t.Fatalf("mark not saved: %+v", mark)
			}
			review, err := os.ReadFile(ReviewPathsFor(s.critJSONPath()).Review)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(review), "func shown") || strings.Contains(string(review), `"content"`) {
				t.Fatalf("text written to the review file: %s", review)
			}
		})
	}
}

// jjLikeVCS is a backend whose branch scope covers the working copy.
type jjLikeVCS struct{ *vcs.GitVCS }

func (jjLikeVCS) Name() string { return "jj" }

func TestSetViewedFiles_ViewedTextByScope(t *testing.T) {
	const committed, edited = "package main\n", "package main\n\nfunc edited() {}\n"
	tests := []struct {
		name, scope, shown string
		backend            vcs.VCS
		focus              Focus
		saved              bool
	}{
		{"branch scope, uncommitted edit", "branch", edited, &vcs.GitVCS{}, Focus{}, false},
		{"branch scope, clean file", "branch", committed, &vcs.GitVCS{}, Focus{}, true},
		{"all scope, uncommitted edit", "all", edited, &vcs.GitVCS{}, Focus{}, true},
		{"no scope, uncommitted edit", "", edited, &vcs.GitVCS{}, Focus{}, true},
		{"branch scope that covers the working copy", "branch", edited, jjLikeVCS{&vcs.GitVCS{}}, Focus{}, true},
		{"range focus", "branch", edited, &vcs.GitVCS{}, Focus{Kind: FocusRange}, true},
		{"no version control", "branch", edited, nil, Focus{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := initTestRepo(t)
			writeFile(t, filepath.Join(repo, "main.go"), committed)
			gitT(t, repo, "add", "main.go")
			gitT(t, repo, "commit", "-m", "add main")
			s := viewedTestSession(t)
			s.RepoRoot, s.VCS, s.Focus = repo, tt.backend, tt.focus

			u := viewedWith("main.go", tt.shown)
			u.Scope = tt.scope
			if err := s.SetViewedFiles([]ViewedUpdate{u}); err != nil {
				t.Fatal(err)
			}
			if got := len(savedViewedTexts(t, s)) == 1; got != tt.saved {
				t.Errorf("text saved = %v, want %v", got, tt.saved)
			}
			if !mustViewed(t, s)["main.go"].Viewed {
				t.Error("mark not saved")
			}
		})
	}
}

func TestSetViewedFiles_TextWriteFailureKeepsMark(t *testing.T) {
	s := viewedTestSession(t)
	if err := s.SetViewedFiles([]ViewedUpdate{{Path: "plan.md", Viewed: true}}); err != nil {
		t.Fatal(err)
	}
	// A file where the folder belongs makes every text write fail.
	writeFile(t, ReviewPathsFor(s.critJSONPath()).Viewed, "")
	if err := s.SetViewedFiles([]ViewedUpdate{viewedWith("main.go", "package main\n")}); err != nil {
		t.Fatal(err)
	}
	if !mustViewed(t, s)["main.go"].Viewed {
		t.Fatal("mark lost with the text")
	}
}

func mustSinceViewed(t *testing.T, s *Session, path string) []diff.DiffHunk {
	t.Helper()
	got, ok, err := s.SinceViewedDiff(path)
	if err != nil || !ok {
		t.Fatalf("no diff: ok=%v err=%v", ok, err)
	}
	if got["file_hash"] != s.FileByPath(path).FileHash {
		t.Fatalf("file_hash = %v", got["file_hash"])
	}
	hunks := got["hunks"].([]diff.DiffHunk)
	if hunks == nil {
		t.Fatal("hunks must not be nil")
	}
	return hunks
}

func TestSinceViewedDiff_Hunks(t *testing.T) {
	tests := []struct {
		name            string
		viewed, current string
		want            [][]string // per hunk: type and text of each line
	}{
		{"last line", "a\nb\n", "a\nc\n", [][]string{{"context a", "del b", "add c"}}},
		{"crlf", "a\r\nb\r\nc\r\n", "a\r\nx\r\nc\r\n", [][]string{{"context a\r", "del b\r", "add x\r", "context c\r"}}},
		{"final newline only", "a\nb", "a\nb\n", [][]string{}},
		{"unchanged", "a\n", "a\n", [][]string{}},
		{"empty viewed text", "", "a\nb\n", [][]string{{"add a", "add b"}}},
		{"emptied file", "a\nb\n", "", [][]string{{"del a", "del b"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := viewedTestSession(t)
			if err := s.SetViewedFiles([]ViewedUpdate{viewedWith("main.go", tt.viewed)}); err != nil {
				t.Fatal(err)
			}
			setSessionContent(s, "main.go", tt.current)
			got := [][]string{}
			for _, h := range mustSinceViewed(t, s, "main.go") {
				var lines []string
				for _, l := range h.Lines {
					lines = append(lines, l.Type+" "+l.Content)
				}
				got = append(got, lines)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSinceViewedDiff_Unavailable(t *testing.T) {
	text := "package main\n"
	tests := []struct {
		name  string
		path  string
		marks []ViewedUpdate
		setup func(t *testing.T, s *Session)
	}{
		{name: "no mark", path: "main.go"},
		{name: "unknown path", path: "../secret"},
		{name: "unticked", path: "main.go", marks: []ViewedUpdate{viewedWith("main.go", text),
			{Path: "main.go", FileHash: fileHash([]byte(text))}}},
		{name: "auto", path: "main.go", marks: []ViewedUpdate{viewedWith("main.go", text),
			{Path: "main.go", Viewed: true, Auto: true, FileHash: fileHash([]byte(text))}}},
		{name: "no hash", path: "main.go", marks: []ViewedUpdate{{Path: "main.go", Viewed: true}}},
		{name: "no saved text", path: "main.go", marks: []ViewedUpdate{viewedWith("main.go", text)},
			setup: func(t *testing.T, s *Session) {
				if err := os.RemoveAll(ReviewPathsFor(s.critJSONPath()).Viewed); err != nil {
					t.Fatal(err)
				}
			}},
		{name: "hash is a path", path: "main.go", marks: []ViewedUpdate{{Path: "main.go", Viewed: true, FileHash: "sha256:../../x"}},
			setup: func(t *testing.T, s *Session) {
				paths := ReviewPathsFor(s.critJSONPath())
				if err := os.MkdirAll(paths.Viewed, 0o700); err != nil {
					t.Fatal(err)
				}
				writeFile(t, filepath.Join(paths.Viewed, "..", "..", "x"), text)
			}},
		{name: "deleted file", path: "main.go", marks: []ViewedUpdate{viewedWith("main.go", text)},
			setup: func(t *testing.T, s *Session) {
				f := s.FileByPath("main.go")
				f.Status, f.Content, f.FileHash = "deleted", "", ""
				if err := os.Remove(f.AbsPath); err != nil {
					t.Fatal(err)
				}
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := viewedTestSession(t)
			for _, m := range tt.marks {
				if err := s.SetViewedFiles([]ViewedUpdate{m}); err != nil {
					t.Fatal(err)
				}
			}
			if tt.setup != nil {
				tt.setup(t, s)
			}
			if got, ok, err := s.SinceViewedDiff(tt.path); ok || err != nil {
				t.Fatalf("got %v, ok=%v, err=%v", got, ok, err)
			}
		})
	}
}

func TestSinceViewedDiff_ReopenedReview(t *testing.T) {
	first := viewedTestSession(t)
	if err := first.SetViewedFiles([]ViewedUpdate{viewedWith("main.go", "a\nb\n")}); err != nil {
		t.Fatal(err)
	}
	setSessionContent(first, "main.go", "a\nc\n")
	second := newTestSession(t)
	second.OutputDir = first.OutputDir
	setSessionContent(second, "main.go", "a\nc\n")
	if first.critJSONPath() != second.critJSONPath() {
		t.Fatalf("sessions use different reviews: %s, %s", first.critJSONPath(), second.critJSONPath())
	}
	want := mustSinceViewed(t, first, "main.go")
	if got := mustSinceViewed(t, second, "main.go"); len(got) != 1 || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestSinceViewedDiff_UsesMarkOfCurrentFocus(t *testing.T) {
	s := viewedTestSession(t)
	layer := func(n int) Focus {
		return Focus{Kind: FocusRange, ChangeNumber: n, HeadSHA: "head", DiffScope: DiffScopeLayer, IsStacked: true}
	}
	for n, viewed := range map[int]string{7: "seven\n", 8: "eight\n"} {
		s.Focus = layer(n)
		if err := s.SetViewedFiles([]ViewedUpdate{viewedWith("main.go", viewed)}); err != nil {
			t.Fatal(err)
		}
	}
	setSessionContent(s, "main.go", "now\n")
	for n, viewed := range map[int]string{7: "seven", 8: "eight"} {
		s.Focus = layer(n)
		hunks := mustSinceViewed(t, s, "main.go")
		if len(hunks) != 1 || hunks[0].Lines[0].Content != viewed {
			t.Fatalf("layer %d: %+v", n, hunks)
		}
	}
	s.Focus = Focus{}
	if _, ok, err := s.SinceViewedDiff("main.go"); ok || err != nil {
		t.Fatalf("working tree uses a layer's mark: ok=%v err=%v", ok, err)
	}
}

func TestSinceViewedDiff_FileCreatedAfterStartup(t *testing.T) {
	dir := newBranchChangeRepo(t)
	s := startAllScopeSession(t)
	if err := s.SetViewedFiles([]ViewedUpdate{viewedWith("new.go", "package sample\n")}); err != nil {
		t.Fatal(err)
	}
	current := "package other\n"
	writeFile(t, filepath.Join(dir, "new.go"), current)
	if s.FileByPath("new.go") != nil {
		t.Fatal("new.go must not be in the session")
	}
	got, ok, err := s.SinceViewedDiff("new.go")
	if err != nil || !ok {
		t.Fatalf("no diff: ok=%v err=%v", ok, err)
	}
	if got["file_hash"] != fileHash([]byte(current)) || len(got["hunks"].([]diff.DiffHunk)) != 1 {
		t.Fatalf("got %+v", got)
	}
}
