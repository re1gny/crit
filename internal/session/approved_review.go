package session

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/tomasz-tomczyk/crit/internal/daemon"
)

// StoredReview is what an agent needs to work with a review after it was
// approved.
type StoredReview struct {
	// ID is what `crit resume` and `crit cleanup` know the review by. It is
	// empty for a review they do not look for: a plan, or one under --output.
	ID string
	// CommentIDs and Summaries are the remarks nobody has processed yet.
	CommentIDs []string
	Summaries  []string
	// CleanupCmd deletes the review in place of cleanup_on_approve, as long as
	// the review stays as it is now. It is empty when that setting is off or
	// the review has no remarks to keep it for.
	CleanupCmd string
}

// HasRemarks reports whether there is something to process.
func (r StoredReview) HasRemarks() bool {
	return len(r.CommentIDs)+len(r.Summaries) > 0
}

// DescribeStoredReview describes the review at reviewPath. cleanupOnApprove is
// its project's setting.
func DescribeStoredReview(reviewPath string, cj CritJSON, approved, cleanupOnApprove bool) StoredReview {
	var review StoredReview
	// The review file may not exist yet: a review with only a summary is first
	// saved on finish.
	key := filepath.Base(reviewPath)
	if dirs, err := daemon.AllReviewsDirs(); err == nil && daemon.ValidSessionKey(key) && slices.Contains(dirs, filepath.Dir(reviewPath)) {
		review.ID = key
	}

	responses := responsesByTime(cj)
	var processed []Response
	// With the setting on, a review that is still there was not processed.
	// With it off the review stays, and an earlier approval covered the
	// remarks made before it.
	if !cleanupOnApprove {
		for i := len(responses) - 2; i >= 0; i-- {
			if responses[i].State == ResponseApproved {
				processed = responses[:i+1]
				break
			}
		}
	}
	review.CommentIDs = commentsAfter(cj, processed, true)
	review.Summaries = []string{}
	for _, r := range responses[len(processed):] {
		if r.Body != "" {
			review.Summaries = append(review.Summaries, r.Body)
		}
	}

	if approved && cleanupOnApprove && review.ID != "" && review.HasRemarks() {
		review.CleanupCmd = "crit cleanup " + review.ID + " --if-match " + reviewFingerprint(cj)
	}
	return review
}

// isApproved reports whether the latest response is an approval that covers
// everything the reviewer has said.
func isApproved(cj CritJSON) bool {
	responses := responsesByTime(cj)
	if len(responses) == 0 {
		return false
	}
	last := responses[len(responses)-1]
	// crit-web counts rounds on its own, so only a local response can be
	// compared with the review's round.
	newRound := last.Origin != ResponseOriginWeb && cj.ReviewRound > last.ReviewRound
	return last.State == ResponseApproved && !newRound && len(commentsAfter(cj, responses, false)) == 0
}

// responsesByTime sorts by submission time: a pulled crit-web response is
// appended to the list even when it is older than the local ones.
func responsesByTime(cj CritJSON) []Response {
	responses := slices.Clone(cj.Responses)
	slices.SortStableFunc(responses, func(a, b Response) int {
		return parseTime(a.SubmittedAt).Compare(parseTime(b.SubmittedAt))
	})
	return responses
}

// commentsAfter returns the ids of the comments the reviewer added or replied
// to after the last of responses. A reply pulled from crit-web has no date:
// undated says whether it counts.
func commentsAfter(cj CritJSON, responses []Response, undated bool) []string {
	var after time.Time
	// A comment pulled from crit-web is dated by the pull, which is later than
	// the response it came with.
	submitted := map[string]bool{}
	for _, r := range responses {
		after = parseTime(r.SubmittedAt)
		for _, id := range r.CommentIDs {
			submitted[id] = true
		}
	}
	reviewers := map[string]bool{}
	for _, r := range cj.Responses {
		reviewers[r.Author] = true
	}
	ids := []string{}
	add := func(comments []Comment) {
		for _, c := range comments {
			isNew := len(responses) == 0 || !submitted[c.ID] && parseTime(c.CreatedAt).After(after)
			for _, r := range c.Replies {
				if r.Author == c.Author || reviewers[r.Author] {
					isNew = isNew || parseTime(r.CreatedAt).After(after) || undated && r.CreatedAt == ""
				}
			}
			if isNew {
				ids = append(ids, c.ID)
			}
		}
	}
	add(cj.ReviewComments)
	for _, path := range slices.Sorted(maps.Keys(cj.Files)) {
		add(cj.Files[path].Comments)
	}
	return ids
}

// parseTime returns the zero time for a missing or malformed value.
func parseTime(value string) time.Time {
	t, _ := time.Parse(time.RFC3339, value)
	return t
}

// reviewFingerprint identifies what was said in the review. It leaves out
// what crit rewrites on its own, such as line numbers, timestamps and order.
func reviewFingerprint(cj CritJSON) string {
	said := [][]string{{"round", strconv.Itoa(cj.ReviewRound)}}
	add := func(comments []Comment) {
		for _, c := range comments {
			said = append(said, []string{"comment", c.ID, c.Body})
			for _, r := range c.Replies {
				said = append(said, []string{"reply", c.ID, r.Body})
			}
		}
	}
	add(cj.ReviewComments)
	for _, f := range cj.Files {
		add(f.Comments)
	}
	for _, r := range cj.Responses {
		said = append(said, []string{"response", r.State, r.Body})
	}
	slices.SortFunc(said, slices.Compare)
	data, _ := json.Marshal(said)
	return fmt.Sprintf("%x", sha256.Sum256(data))[:12]
}

// CleanupApprovedReview deletes one review the way cleanup_on_approve does.
// It refuses when fingerprint, taken from a CleanupCmd, no longer matches,
// so remarks the caller has not seen are never deleted.
func CleanupApprovedReview(key, fingerprint string) error {
	dir, ok := daemon.FindReviewDir(key)
	if !ok {
		return fmt.Errorf("no review found for session %s: it may already be deleted", key)
	}
	if err := checkFingerprint(dir, fingerprint); err != nil {
		return err
	}

	entry, alive := daemon.FindAliveSession(key)
	if alive {
		if daemon.HasReviewClient(entry) {
			return fmt.Errorf("review %s is open and waiting for the reviewer: finish it first", key)
		}
		if daemon.RequestShutdown(entry) != daemon.ShutdownAccepted || !waitForDaemonExit(entry.PID) {
			return fmt.Errorf("the daemon of review %s did not stop: run crit stop in %s and try again", key, entry.CWD)
		}
	}

	err := fmt.Errorf("review %s was opened again", key)
	daemon.UnlessSessionTakenOver(key, entry.PID, func() {
		// The stopping daemon may have saved remarks made since the first check.
		if err = checkFingerprint(dir, fingerprint); err != nil {
			return
		}
		cleanupOnApproval(true, dir, true)
		if checkFingerprint(dir, fingerprint) == nil {
			err = fmt.Errorf("could not delete %s", dir)
		}
	})
	return err
}

func checkFingerprint(dir, want string) error {
	data, err := ReadFileShared(ReviewPathsFor(dir).Review)
	if err != nil {
		return err
	}
	var cj CritJSON
	if err := json.Unmarshal(data, &cj); err != nil {
		return fmt.Errorf("invalid review file: %w", err)
	}
	if reviewFingerprint(cj) != want {
		return errors.New("the review changed since this command was printed: read it again and take the new command from crit resume --list --json")
	}
	return nil
}
