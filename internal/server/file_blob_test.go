package server

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

const testPNG = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"

func newBlobTestServer(t *testing.T) *Server {
	t.Helper()
	s, session := newTestServer(t)
	session.Lock()
	session.Files = append(session.Files,
		&FileEntry{Path: "logo.png", Status: "modified", FileType: "image", Content: testPNG, PreviousContent: "old png", Comments: []Comment{}},
		&FileEntry{Path: "gone.png", Status: "deleted", FileType: "image", Comments: []Comment{}},
	)
	session.Unlock()
	return s
}

func TestHandleFileBlob(t *testing.T) {
	s := newBlobTestServer(t)
	tests := []struct {
		method, url string
		code        int
		body        string
	}{
		{"GET", "/api/file/blob?path=logo.png&side=new", 200, testPNG},
		{"GET", "/api/file/blob?path=logo.png&side=old", 200, "old png"},
		{"GET", "/api/file/blob?path=test.md&side=old", 404, ""},
		{"GET", "/api/file/blob?path=gone.png&side=new", 404, ""},
		{"GET", "/api/file/blob?path=missing.png&side=new", 404, ""},
		{"GET", "/api/file/blob?path=logo.png", 400, ""},
		{"GET", "/api/file/blob?path=logo.png&side=both", 400, ""},
		{"POST", "/api/file/blob?path=logo.png&side=new", 405, ""},
	}
	for _, tc := range tests {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(tc.method, tc.url, nil))
		if w.Code != tc.code {
			t.Errorf("%s %s: status = %d, want %d", tc.method, tc.url, w.Code, tc.code)
			continue
		}
		if tc.code == 200 && w.Body.String() != tc.body {
			t.Errorf("%s %s: body = %q, want %q", tc.method, tc.url, w.Body.String(), tc.body)
		}
	}
}

func TestHandleFileBlob_Headers(t *testing.T) {
	s := newBlobTestServer(t)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("HEAD", "/api/file/blob?path=logo.png&side=new", nil))
	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	want := map[string]string{
		"Content-Type":            "image/png",
		"Content-Length":          "16",
		"Content-Security-Policy": "sandbox",
		"X-Content-Type-Options":  "nosniff",
	}
	for name, value := range want {
		if got := w.Header().Get(name); got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}
	if w.Body.Len() != 0 {
		t.Errorf("HEAD body length = %d, want 0", w.Body.Len())
	}
}

func TestHandleFile_ImageHasNoContent(t *testing.T) {
	s := newBlobTestServer(t)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", "/api/file?path=logo.png", nil))
	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["content"] != "" || resp["file_type"] != "image" {
		t.Errorf("content = %q, file_type = %q; want empty content and image", resp["content"], resp["file_type"])
	}
}

func TestHandleFileDiff_ImageHasNoText(t *testing.T) {
	s := newBlobTestServer(t)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", "/api/file/diff?path=logo.png", nil))
	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	if got := w.Body.String(); got != "{\"hunks\":[]}\n" {
		t.Errorf("body = %s, want only empty hunks", got)
	}

	w = httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", "/api/file/diff?path=missing.png", nil))
	if w.Code != 404 {
		t.Errorf("missing.png status = %d, want 404", w.Code)
	}
}
