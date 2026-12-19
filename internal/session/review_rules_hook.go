package session

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/tomasz-tomczyk/crit/internal/vcs"
)

// RunReviewRulesHook is the SessionStart and SubagentStart hook handler that
// tells the agent where the project's REVIEW.md is. It prints nothing when
// there is none, and never fails: it runs at the start of every session.
func RunReviewRulesHook(stdin io.Reader, stdout io.Writer) {
	var event struct {
		Name string `json:"hook_event_name"`
		CWD  string `json:"cwd"`
	}
	if json.NewDecoder(stdin).Decode(&event) != nil || event.Name == "" || event.CWD == "" {
		return
	}
	// One file serves every worktree, so it is read from the main one.
	root, err := vcs.MainWorktree(event.CWD)
	if err != nil {
		root = event.CWD
	}
	rules := filepath.Join(root, "REVIEW.md")
	if info, err := os.Stat(rules); err != nil || info.IsDir() {
		return
	}
	// SubagentStart ignores plain stdout, so both events get the JSON form.
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(map[string]any{
		"hookSpecificOutput": map[string]string{
			"hookEventName": event.Name,
			"additionalContext": fmt.Sprintf("This project's review rules are in %s. They apply both to writing and to reviewing changes: "+
				"read the file before either, and check the changes against it before handing the work over.", rules),
		},
	})
}
