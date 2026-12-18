package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func viewedRequest(t *testing.T, s *Server, method, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/api/viewed", strings.NewReader(body))
	w := httptest.NewRecorder()
	s.handleViewed(w, req)
	return w
}

func TestHandleViewed_RoundTrip(t *testing.T) {
	s, sess := newTestServer(t)
	sess.OutputDir = t.TempDir()

	w := viewedRequest(t, s, http.MethodGet, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"files":{}`) {
		t.Fatalf("empty GET: %d %s", w.Code, w.Body)
	}

	w = viewedRequest(t, s, http.MethodPut, `{"files":[{"path":"test.md","viewed":true,"file_hash":"sha256:a"}]}`)
	if w.Code != http.StatusNoContent {
		t.Fatalf("PUT: %d %s", w.Code, w.Body)
	}

	w = viewedRequest(t, s, http.MethodGet, "")
	var got struct {
		Files map[string]struct {
			Viewed   bool   `json:"viewed"`
			FileHash string `json:"file_hash"`
		} `json:"files"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Files["test.md"].Viewed || got.Files["test.md"].FileHash != "sha256:a" {
		t.Fatalf("GET after PUT: %s", w.Body)
	}
}

func TestHandleViewed_Errors(t *testing.T) {
	tests := []struct {
		name, method, body string
		want               int
	}{
		{"invalid json", http.MethodPut, "{", http.StatusBadRequest},
		{"missing path", http.MethodPut, `{"files":[{"viewed":true}]}`, http.StatusBadRequest},
		{"wrong method", http.MethodPost, "{}", http.StatusMethodNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, sess := newTestServer(t)
			sess.OutputDir = t.TempDir()
			if w := viewedRequest(t, s, tt.method, tt.body); w.Code != tt.want {
				t.Fatalf("got %d, want %d", w.Code, tt.want)
			}
		})
	}
}

func viewedBody(t *testing.T, path, text string) string {
	t.Helper()
	sum := sha256.Sum256([]byte(text))
	body, err := json.Marshal(map[string]any{"files": []map[string]any{{
		"path": path, "viewed": true, "file_hash": "sha256:" + hex.EncodeToString(sum[:]), "content": text,
	}}})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestHandleFileDiff_SinceViewed(t *testing.T) {
	s, sess := newTestServer(t)
	sess.OutputDir = t.TempDir()
	if w := viewedRequest(t, s, http.MethodPut, viewedBody(t, "test.md", "line1\nold\nline3\n")); w.Code != http.StatusNoContent {
		t.Fatalf("PUT: %d %s", w.Code, w.Body)
	}
	tests := []struct {
		name, query string
		want        int
	}{
		{"viewed file", "path=test.md&since=viewed", http.StatusOK},
		{"no mark", "path=other.md&since=viewed", http.StatusNotFound},
		{"unknown since", "path=test.md&since=other", http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			s.handleFileDiff(w, httptest.NewRequest(http.MethodGet, "/api/file/diff?"+tt.query, nil))
			if w.Code != tt.want {
				t.Fatalf("got %d %s, want %d", w.Code, w.Body, tt.want)
			}
			if tt.want != http.StatusOK {
				return
			}
			var got map[string]json.RawMessage
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if len(got) != 2 || string(got["file_hash"]) != `"sha256:testhash"` ||
				!strings.Contains(string(got["hunks"]), `"Content":"old"`) {
				t.Fatalf("body: %s", w.Body)
			}
		})
	}
}

func TestHandleViewed_LargeBody(t *testing.T) {
	s, sess := newTestServer(t)
	sess.OutputDir = t.TempDir()
	if w := viewedRequest(t, s, http.MethodPut, viewedBody(t, "test.md", strings.Repeat("a", 5<<20))); w.Code != http.StatusNoContent {
		t.Fatalf("PUT: %d %s", w.Code, w.Body)
	}
}
