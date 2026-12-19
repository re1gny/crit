package session

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/tomasz-tomczyk/crit/internal/daemon"
	"github.com/tomasz-tomczyk/crit/internal/testutil"
)

func approvedReview(approvedAt string) CritJSON {
	return CritJSON{
		Branch:      "feature",
		ReviewRound: 2,
		Responses:   []Response{{ID: "resp_ok", State: ResponseApproved, ReviewRound: 2, SubmittedAt: approvedAt, Origin: ResponseOriginLocal}},
		Files: map[string]CritJSONFile{"a.go": {Comments: []Comment{{
			ID: "c_1", Author: "Reviewer", Body: "rename", CreatedAt: "2026-03-01T09:00:00Z",
		}}}},
	}
}

func TestIsApproved(t *testing.T) {
	const later = "2026-03-01T11:00:00Z"
	tests := []struct {
		name   string
		change func(*CritJSON)
		want   bool
	}{
		{name: "approved", change: func(*CritJSON) {}, want: true},
		{name: "never finished", change: func(cj *CritJSON) { cj.Responses = nil }},
		{name: "changes requested later", change: func(cj *CritJSON) {
			cj.Responses = append(cj.Responses, Response{ID: "r2", State: ResponseChangesRequested, ReviewRound: 2, SubmittedAt: later})
		}},
		{name: "older web response pulled after the approval", change: func(cj *CritJSON) {
			cj.Responses = append(cj.Responses, Response{ID: "web_1", State: ResponseCommented, SubmittedAt: "2026-03-01T08:00:00+00:00", Origin: ResponseOriginWeb})
		}, want: true},
		{name: "new round", change: func(cj *CritJSON) { cj.ReviewRound = 3 }},
		{name: "approved on crit-web, which counts its own rounds", change: func(cj *CritJSON) {
			cj.Responses[0].Origin = ResponseOriginWeb
			cj.Responses[0].ReviewRound = 1
		}, want: true},
		{name: "new comment", change: func(cj *CritJSON) {
			cj.ReviewComments = []Comment{{ID: "r_1", CreatedAt: later}}
		}},
		{name: "comment pulled with the approval", change: func(cj *CritJSON) {
			cj.Responses[0].CommentIDs = []string{"web-1"}
			cj.ReviewComments = []Comment{{ID: "web-1", CreatedAt: later}}
		}, want: true},
		{name: "reviewer replies", change: func(cj *CritJSON) {
			cj.Files["a.go"].Comments[0].Replies = []Reply{{Author: "Reviewer", CreatedAt: later}}
		}},
		{name: "reviewer replies in another author's thread", change: func(cj *CritJSON) {
			cj.Responses[0].Author = "Reviewer"
			cj.ReviewComments = []Comment{{ID: "r_1", Author: "Claude Code", Replies: []Reply{{Author: "Reviewer", CreatedAt: later}}}}
		}},
		{name: "undated reply pulled from crit-web", change: func(cj *CritJSON) {
			cj.Files["a.go"].Comments[0].Replies = []Reply{{Author: "Reviewer"}}
		}, want: true},
		{name: "agent replies", change: func(cj *CritJSON) {
			cj.Files["a.go"].Comments[0].UpdatedAt = later
			cj.Files["a.go"].Comments[0].Replies = []Reply{{Author: "Claude Code", CreatedAt: later}}
		}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cj := approvedReview("2026-03-01T10:00:00Z")
			tt.change(&cj)
			if got := isApproved(cj); got != tt.want {
				t.Errorf("isApproved() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestReviewFingerprint(t *testing.T) {
	tests := []struct {
		name   string
		change func(*CritJSON)
		same   bool
	}{
		{name: "comment edited", change: func(cj *CritJSON) { cj.Files["a.go"].Comments[0].Body = "rename both" }},
		{name: "comment added", change: func(cj *CritJSON) { cj.Files["b.go"] = CritJSONFile{Comments: []Comment{{ID: "c_2"}}} }},
		{name: "review comment added", change: func(cj *CritJSON) { cj.ReviewComments = []Comment{{ID: "r_1"}} }},
		{name: "reply without a timestamp", change: func(cj *CritJSON) { cj.Files["a.go"].Comments[0].Replies = []Reply{{Body: "no"}} }},
		{name: "another response", change: func(cj *CritJSON) { cj.Responses = append(cj.Responses, Response{State: ResponseApproved}) }},
		{name: "new round", change: func(cj *CritJSON) { cj.ReviewRound = 3 }},
		{name: "responses reordered", same: true, change: func(cj *CritJSON) { slices.Reverse(cj.Responses) }},
		{name: "bookkeeping", same: true, change: func(cj *CritJSON) {
			cj.UpdatedAt = "2026-03-02T10:00:00Z"
			cj.ReviewComments = []Comment{}
			cj.Files["b.go"] = CritJSONFile{Comments: []Comment{}}
			cj.Files["a.go"].Comments[0].StartLine = 7
			cj.Files["a.go"].Comments[0].UpdatedAt = "2026-03-02T10:00:00Z"
			cj.Files["a.go"].Comments[0].Replies = []Reply{}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cj := approvedReview("2026-03-01T10:00:00Z")
			cj.Responses = append(cj.Responses, Response{State: ResponseCommented, Body: "see below"})
			before := reviewFingerprint(cj)
			tt.change(&cj)
			if same := reviewFingerprint(cj) == before; same != tt.same {
				t.Errorf("fingerprint unchanged = %v, want %v", same, tt.same)
			}
		})
	}
}

func TestDescribeStoredReview(t *testing.T) {
	testutil.SetHome(t, t.TempDir())
	const key = "aaaaaaaaaaaa"
	dir, err := daemon.ReviewFilePath(key)
	if err != nil {
		t.Fatal(err)
	}
	seedReview(t, "cccccccccccc", CritJSON{})

	approved := approvedReview("2026-03-01T10:00:00Z")
	noRemarks := approved
	noRemarks.Files = nil
	summaryOnly := noRemarks
	summaryOnly.Responses = []Response{{State: ResponseApproved, Body: "ship it", ReviewRound: 2, SubmittedAt: "2026-03-01T10:00:00Z"}}
	again := approved
	again.Responses = append(slices.Clone(summaryOnly.Responses), Response{State: ResponseApproved, ReviewRound: 2, SubmittedAt: "2026-03-01T12:00:00Z"})
	againWithMore := again
	againWithMore.ReviewComments = []Comment{{ID: "r_1", CreatedAt: "2026-03-01T11:00:00Z"}}

	againWithReply := again
	againWithReply.ReviewComments = []Comment{{ID: "r_2", Author: "Ana", CreatedAt: "2026-03-01T09:00:00Z", Replies: []Reply{{Author: "Ana"}}}}

	tests := []struct {
		name       string
		path       string
		review     CritJSON
		unapproved bool
		keep       bool // cleanup_on_approve is off
		ids        []string
		summaries  []string
		cleanup    bool
	}{
		{name: "comment", review: approved, ids: []string{"c_1"}, cleanup: true},
		{name: "summary", review: summaryOnly, summaries: []string{"ship it"}, cleanup: true},
		{name: "no remarks", review: noRemarks},
		{name: "not approved", review: approved, unapproved: true, ids: []string{"c_1"}},
		{name: "approved again before it was processed", review: again, ids: []string{"c_1"}, summaries: []string{"ship it"}, cleanup: true},
		{name: "kept", review: approved, keep: true, ids: []string{"c_1"}},
		{name: "kept and approved again", review: again, keep: true},
		{name: "kept and approved again with a new comment", review: againWithMore, keep: true, ids: []string{"r_1"}},
		{name: "kept and approved again with a reply pulled from crit-web", review: againWithReply, keep: true, ids: []string{"r_2"}},
		{name: "stored elsewhere", path: filepath.Join(t.TempDir(), key), review: approved, ids: []string{"c_1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, wantID, wantCmd := dir, key, ""
			if tt.path != "" {
				path, wantID = tt.path, ""
			}
			if tt.cleanup {
				wantCmd = "crit cleanup " + key + " --if-match " + reviewFingerprint(tt.review)
			}
			got := DescribeStoredReview(path, tt.review, !tt.unapproved, !tt.keep)
			if got.ID != wantID || got.CleanupCmd != wantCmd {
				t.Errorf("ID, CleanupCmd = %q, %q; want %q, %q", got.ID, got.CleanupCmd, wantID, wantCmd)
			}
			if !slices.Equal(got.CommentIDs, tt.ids) || !slices.Equal(got.Summaries, tt.summaries) {
				t.Errorf("remarks = %q, %q; want %q, %q", got.CommentIDs, got.Summaries, tt.ids, tt.summaries)
			}
		})
	}
}

func TestCleanupApprovedReview(t *testing.T) {
	const key = "aaaaaaaaaaaa"
	approved := approvedReview("2026-03-01T10:00:00Z")
	viewed := approvedReview("2026-03-01T10:00:00Z")
	viewed.ChangeViewedFiles = map[string]map[string]ViewedFile{"pr": {"a.go": {HeadSHA: "abc"}}}

	tests := []struct {
		name         string
		review       CritJSON
		fingerprint  string
		wantErr      string
		wantViewed   bool
		wantComments bool
	}{
		{name: "approved", review: approved, fingerprint: reviewFingerprint(approved)},
		{name: "pushable viewed marks stay", review: viewed, fingerprint: reviewFingerprint(viewed), wantViewed: true},
		{name: "changed since", review: approved, fingerprint: "000000000000", wantErr: "changed since", wantComments: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.SetHome(t, t.TempDir())
			dir := seedReview(t, key, tt.review)
			checkCleanupError(t, CleanupApprovedReview(key, tt.fingerprint), tt.wantErr)

			var left CritJSON
			data, err := os.ReadFile(filepath.Join(dir, "review.json"))
			if err == nil {
				if err := json.Unmarshal(data, &left); err != nil {
					t.Fatal(err)
				}
			}
			if got := len(left.Files) > 0; got != tt.wantComments {
				t.Errorf("comments left = %v, want %v", got, tt.wantComments)
			}
			if got := len(left.ChangeViewedFiles) > 0; got != tt.wantViewed {
				t.Errorf("viewed marks left = %v, want %v", got, tt.wantViewed)
			}
		})
	}

	t.Run("already deleted", func(t *testing.T) {
		testutil.SetHome(t, t.TempDir())
		checkCleanupError(t, CleanupApprovedReview(key, "000000000000"), "already be deleted")
	})
}

func TestCleanupApprovedReview_RunningDaemon(t *testing.T) {
	const key = "aaaaaaaaaaaa"
	tests := []struct {
		name        string
		clients     any
		newRemark   bool // the daemon saves a new remark while it stops
		successor   bool // another daemon registers while this one stops
		survives    bool
		wantStopped bool
		wantErr     string
	}{
		{name: "nobody waits on it", clients: 0, wantStopped: true},
		{name: "an agent waits for the reviewer", clients: 1, wantErr: "waiting for the reviewer"},
		{name: "daemon does not say who waits", clients: nil, wantErr: "waiting for the reviewer"},
		{name: "remark saved while stopping", clients: 0, newRemark: true, wantStopped: true, wantErr: "changed since"},
		{name: "opened again while stopping", clients: 0, successor: true, wantStopped: true, wantErr: "opened again"},
		{name: "does not exit", clients: 0, survives: true, wantStopped: true, wantErr: "did not stop"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.SetHome(t, t.TempDir())
			review := approvedReview("2026-03-01T10:00:00Z")
			dir := seedReview(t, key, review)
			fingerprint := reviewFingerprint(review)

			stopped := false
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/shutdown" {
					stopped = true
					_ = json.NewEncoder(w).Encode(map[string]string{"status": "stopping"})
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "review_clients": tt.clients})
			}))
			t.Cleanup(ts.Close)
			port, _ := strconv.Atoi(ts.URL[strings.LastIndex(ts.URL, ":")+1:])
			entry := daemon.SessionEntry{PID: os.Getpid(), Port: port, ReviewPath: dir}
			if err := daemon.WriteSessionFile(key, entry); err != nil {
				t.Fatal(err)
			}

			origWait := waitForDaemonExit
			t.Cleanup(func() { waitForDaemonExit = origWait })
			waitForDaemonExit = func(int) bool {
				if tt.newRemark {
					review.ReviewComments = []Comment{{ID: "r_new", CreatedAt: "2026-03-01T12:00:00Z"}}
					seedReview(t, key, review)
				}
				if tt.successor {
					next := entry
					next.PID++
					if err := daemon.WriteSessionFile(key, next); err != nil {
						t.Error(err)
					}
				}
				return !tt.survives
			}

			checkCleanupError(t, CleanupApprovedReview(key, fingerprint), tt.wantErr)
			if stopped != tt.wantStopped {
				t.Errorf("shutdown requested = %v, want %v", stopped, tt.wantStopped)
			}
			_, err := os.Stat(filepath.Join(dir, "review.json"))
			if removed := os.IsNotExist(err); removed != (tt.wantErr == "") {
				t.Errorf("review removed = %v with error %q", removed, tt.wantErr)
			}
		})
	}
}

func checkCleanupError(t *testing.T, err error, want string) {
	t.Helper()
	if want == "" {
		if err != nil {
			t.Fatalf("CleanupApprovedReview: %v", err)
		}
		return
	}
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("CleanupApprovedReview error = %v, want one containing %q", err, want)
	}
}
