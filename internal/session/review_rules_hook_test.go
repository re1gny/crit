package session

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tomasz-tomczyk/crit/internal/testutil"
)

func runReviewRulesHook(t *testing.T, event, cwd string) string {
	t.Helper()
	in, err := json.Marshal(map[string]string{"hook_event_name": event, "cwd": cwd})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	RunReviewRulesHook(bytes.NewReader(in), &out)
	return out.String()
}

func TestRunReviewRulesHook(t *testing.T) {
	repo := testutil.InitTestRepo(t)
	worktree := filepath.Join(t.TempDir(), "linked")
	testutil.Git(t, repo, "worktree", "add", "-q", worktree)
	plain := t.TempDir()

	if got := runReviewRulesHook(t, "SessionStart", repo); got != "" {
		t.Errorf("without REVIEW.md the hook printed %q", got)
	}

	testutil.WriteFile(t, filepath.Join(repo, "REVIEW.md"), "- rule\n")
	testutil.WriteFile(t, filepath.Join(plain, "REVIEW.md"), "- rule\n")
	for _, tt := range []struct{ name, event, cwd, root string }{
		{"main worktree", "SessionStart", repo, repo},
		{"linked worktree, subagent", "SubagentStart", worktree, repo},
		{"outside git", "SessionStart", plain, plain},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got struct {
				Output struct {
					Event   string `json:"hookEventName"`
					Context string `json:"additionalContext"`
				} `json:"hookSpecificOutput"`
			}
			raw := runReviewRulesHook(t, tt.event, tt.cwd)
			if err := json.Unmarshal([]byte(raw), &got); err != nil {
				t.Fatalf("%v in %q", err, raw)
			}
			if got.Output.Event != tt.event {
				t.Errorf("hookEventName = %q, want %q", got.Output.Event, tt.event)
			}
			want := filepath.Join(filepath.Base(tt.root), "REVIEW.md")
			if !strings.Contains(filepath.FromSlash(got.Output.Context), want) {
				t.Errorf("additionalContext = %q, want the path %s", got.Output.Context, want)
			}
		})
	}
}

func TestRunReviewRulesHook_BadInputPrintsNothing(t *testing.T) {
	for _, in := range []string{"", "not json", `{"hook_event_name":"SessionStart"}`} {
		var out bytes.Buffer
		RunReviewRulesHook(strings.NewReader(in), &out)
		if out.Len() != 0 {
			t.Errorf("input %q printed %q", in, out.String())
		}
	}
}
