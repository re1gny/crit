package server

import (
	"bytes"
	"mime"
	"net/http"
	"path/filepath"
	"time"
)

// handleFileBlob serves one side of a file's diff as raw bytes, so the review
// page can show images:
// GET|HEAD /api/file/blob?path=X&side=old|new[&scope=S][&commit=C]
// (scope and commit as for /api/file/diff).
func (s *Server) handleFileBlob(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	path := r.URL.Query().Get("path")
	side := r.URL.Query().Get("side")
	if path == "" || (side != "old" && side != "new") {
		http.Error(w, "path and side=old|new query parameters required", http.StatusBadRequest)
		return
	}
	data, ok := s.session.Load().FileBlob(path, side, r.URL.Query().Get("scope"), r.URL.Query().Get("commit"))
	if !ok {
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}
	contentType := mime.TypeByExtension(filepath.Ext(path))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	// Same policy as /files/: the page loads this only as <img>, and an SVG
	// opened here directly must not run script on the daemon origin.
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", contentType)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
}
