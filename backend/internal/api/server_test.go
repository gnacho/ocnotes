package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.opencloud.example.com/gnacho/ocnotes/backend/internal/store"
	"git.opencloud.example.com/gnacho/ocnotes/backend/internal/webdav"
	"git.opencloud.example.com/gnacho/ocnotes/backend/internal/webdavtest"
)

// testAuth is the Authorization header value shared by the test store's direct
// setup calls and the handler requests, so both resolve the same fake space.
const testAuth = "Bearer test-token"

var testCred = webdav.Credential{Authorization: testAuth}

// newTestServer builds a Server on a store backed by a WebDAV test double. The
// validator, image proxy and attachment store are nil because the handlers
// under test only use the note store.
func newTestServer(t *testing.T) (*Server, *webdavtest.Server) {
	t.Helper()
	fake := webdavtest.New()
	t.Cleanup(fake.Close)
	s, err := store.Open(t.TempDir(), fake.URL, nil)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return NewServer(Base, s, nil, nil, nil), fake
}

// authedRequest builds a request carrying the test Authorization header, which
// the handlers forward to WebDAV to resolve the caller's space.
func authedRequest(method, path string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, path, body)
	req.Header.Set("Authorization", testAuth)
	return req
}

func TestCapabilitiesJSON(t *testing.T) {
	s, _ := newTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/ocs/v2.php/cloud/capabilities", nil)
	req.Header.Set("Accept", "application/json")
	w := httptest.NewRecorder()
	s.handleCapabilities(w, req)

	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}

	var resp capabilitiesResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode capabilities: %v", err)
	}
	if resp.Ocs.Meta.Status != "ok" || resp.Ocs.Meta.StatusCode != 200 || resp.Ocs.Meta.Message != "OK" {
		t.Fatalf("meta = %+v", resp.Ocs.Meta)
	}
	notes := resp.Ocs.Data.Capabilities.Notes
	if len(notes.APIVersion) != 2 || notes.APIVersion[0] != "0.2" || notes.APIVersion[1] != "1.4" {
		t.Fatalf("api_version = %#v, want [0.2 1.4]", notes.APIVersion)
	}
	if notes.Version != Version {
		t.Fatalf("version = %q, want %q", notes.Version, Version)
	}
}

func TestCapabilitiesFormatParam(t *testing.T) {
	s, _ := newTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/ocs/v2.php/cloud/capabilities?format=json", nil)
	w := httptest.NewRecorder()
	s.handleCapabilities(w, req)

	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	var resp capabilitiesResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode capabilities: %v", err)
	}
	if len(resp.Ocs.Data.Capabilities.Notes.APIVersion) != 2 {
		t.Fatalf("api_version = %#v, want two elements", resp.Ocs.Data.Capabilities.Notes.APIVersion)
	}
}

func TestCapabilitiesXMLDefault(t *testing.T) {
	s, _ := newTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/ocs/v2.php/cloud/capabilities", nil)
	w := httptest.NewRecorder()
	s.handleCapabilities(w, req)

	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "application/xml") {
		t.Fatalf("Content-Type = %q, want application/xml", ct)
	}
	if !strings.Contains(w.Body.String(), "<api_version>") {
		t.Fatalf("xml body missing api_version: %s", w.Body.String())
	}
}

func TestUpdateNoteFavorite(t *testing.T) {
	s, _ := newTestServer(t)

	cases := []struct {
		name string
		body string
		want bool
	}{
		{"one", `{"favorite":1}`, true},
		{"zero", `{"favorite":0}`, false},
		{"true", `{"favorite":true}`, true},
		{"absent", `{"title":"renamed"}`, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			note, err := s.store.CreateNote(context.Background(), testCred, tc.name, "content", "")
			if err != nil {
				t.Fatalf("CreateNote: %v", err)
			}

			req := authedRequest(http.MethodPut, "/notes", strings.NewReader(tc.body))
			req.Header.Set("If-Match", `"`+note.Etag+`"`)
			w := httptest.NewRecorder()
			s.handleUpdateNote(w, req, note.ID)

			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200 (body %s)", w.Code, w.Body.String())
			}

			var got store.Note
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if got.Favorite != tc.want {
				t.Fatalf("favorite = %v, want %v", got.Favorite, tc.want)
			}
		})
	}
}

func TestUpdateNoteIfMatchMismatch(t *testing.T) {
	s, _ := newTestServer(t)

	note, err := s.store.CreateNote(context.Background(), testCred, "title", "content", "")
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}

	req := authedRequest(http.MethodPut, "/notes", strings.NewReader(`{"favorite":1}`))
	req.Header.Set("If-Match", `"wrong-etag"`)
	w := httptest.NewRecorder()
	s.handleUpdateNote(w, req, note.ID)

	if w.Code != http.StatusPreconditionFailed {
		t.Fatalf("status = %d, want 412", w.Code)
	}

	got, err := s.store.GetNote(context.Background(), testCred, note.ID)
	if err != nil {
		t.Fatalf("GetNote: %v", err)
	}
	if got.Favorite {
		t.Fatal("favorite changed despite mismatched If-Match")
	}
}

func TestReadonlyPresent(t *testing.T) {
	s, _ := newTestServer(t)

	note, err := s.store.CreateNote(context.Background(), testCred, "title", "content", "")
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}

	// List response.
	req := authedRequest(http.MethodGet, "/notes", nil)
	w := httptest.NewRecorder()
	s.handleGetNotes(w, req)

	var list []map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("list length = %d, want 1", len(list))
	}
	if _, ok := list[0]["readonly"]; !ok {
		t.Fatalf("list note missing readonly: %v", list[0])
	}

	// Single-note response.
	req = authedRequest(http.MethodGet, "/notes/1", nil)
	w = httptest.NewRecorder()
	s.handleGetNote(w, req, note.ID)

	var single map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &single); err != nil {
		t.Fatalf("decode single: %v", err)
	}
	if _, ok := single["readonly"]; !ok {
		t.Fatalf("single note missing readonly: %v", single)
	}
}

func TestPruneBeforeReturnsStubs(t *testing.T) {
	s, fake := newTestServer(t)

	if _, err := s.store.CreateNote(context.Background(), testCred, "old", "old body", ""); err != nil {
		t.Fatalf("CreateNote old: %v", err)
	}
	if _, err := s.store.CreateNote(context.Background(), testCred, "new", "new body", ""); err != nil {
		t.Fatalf("CreateNote new: %v", err)
	}
	fake.SetModified(testAuth, "old.md", time.Unix(100, 0))
	fake.SetModified(testAuth, "new.md", time.Unix(200, 0))

	req := authedRequest(http.MethodGet, "/notes?pruneBefore=150", nil)
	w := httptest.NewRecorder()
	s.handleGetNotes(w, req)

	var list []map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("list length = %d, want 2 (all notes)", len(list))
	}

	var full, stub map[string]interface{}
	for _, n := range list {
		if _, hasContent := n["content"]; hasContent {
			full = n
		} else {
			stub = n
		}
	}
	if full == nil || stub == nil {
		t.Fatalf("expected one full and one stub note, got %v", list)
	}
	if _, ok := stub["id"]; !ok {
		t.Fatalf("stub missing id: %v", stub)
	}
	if len(stub) != 1 {
		t.Fatalf("stub should only carry id, got %v", stub)
	}

	want := time.Unix(200, 0).Format(http.TimeFormat)
	if got := w.Header().Get("Last-Modified"); got != want {
		t.Fatalf("Last-Modified = %q, want %q", got, want)
	}
}
