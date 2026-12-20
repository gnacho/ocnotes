package store

import (
	"context"
	"database/sql"
	"testing"

	"git.opencloud.example.com/gnacho/ocnotes/backend/internal/webdav"
	"git.opencloud.example.com/gnacho/ocnotes/backend/internal/webdavtest"
)

func openTestStore(t *testing.T) (*Store, *webdavtest.Server) {
	t.Helper()
	fake := webdavtest.New()
	t.Cleanup(fake.Close)
	s, err := Open(t.TempDir(), fake.URL, nil)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, fake
}

func cred(auth string) webdav.Credential {
	return webdav.Credential{Authorization: auth}
}

func TestCreatedNoteIsRealFile(t *testing.T) {
	s, fake := openTestStore(t)
	alice := cred("alice")

	n, err := s.CreateNote(context.Background(), alice, "My note", "body", "work")
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	if n.ID == 0 {
		t.Fatalf("note id = 0, want non-zero")
	}

	content, ok := fake.Content("alice", "work/My note.md")
	if !ok {
		t.Fatalf("note file not found at work/My note.md in the WebDAV space")
	}
	if string(content) != "body" {
		t.Fatalf("file content = %q, want %q", content, "body")
	}
}

func TestNotesIsolatedPerCredential(t *testing.T) {
	s, _ := openTestStore(t)
	if _, err := s.CreateNote(context.Background(), cred("alice"), "alice note", "content", "cat"); err != nil {
		t.Fatalf("CreateNote: %v", err)
	}

	alice, err := s.ListNotes(context.Background(), cred("alice"), "", 0, 0)
	if err != nil {
		t.Fatalf("ListNotes alice: %v", err)
	}
	if len(alice) != 1 {
		t.Fatalf("alice sees %d notes, want 1", len(alice))
	}

	bob, err := s.ListNotes(context.Background(), cred("bob"), "", 0, 0)
	if err != nil {
		t.Fatalf("ListNotes bob: %v", err)
	}
	if len(bob) != 0 {
		t.Fatalf("bob sees %d notes, want 0", len(bob))
	}
}

func TestGetNoteCrossCredentialNotFound(t *testing.T) {
	s, _ := openTestStore(t)
	n, err := s.CreateNote(context.Background(), cred("alice"), "t", "c", "cat")
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	if _, err := s.GetNote(context.Background(), cred("bob"), n.ID); err != sql.ErrNoRows {
		t.Fatalf("GetNote cross-credential err = %v, want sql.ErrNoRows", err)
	}
	if _, err := s.GetNote(context.Background(), cred("alice"), n.ID); err != nil {
		t.Fatalf("GetNote owner err = %v, want nil", err)
	}
}

func TestUpdateNoteCrossCredentialNotFound(t *testing.T) {
	s, _ := openTestStore(t)
	n, err := s.CreateNote(context.Background(), cred("alice"), "t", "c", "cat")
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	title := "hijack"
	if _, err := s.UpdateNote(context.Background(), cred("bob"), n.ID, &title, nil, nil, nil); err != sql.ErrNoRows {
		t.Fatalf("UpdateNote cross-credential err = %v, want sql.ErrNoRows", err)
	}
	got, err := s.GetNote(context.Background(), cred("alice"), n.ID)
	if err != nil {
		t.Fatalf("GetNote owner: %v", err)
	}
	if got.Title != "t" {
		t.Fatalf("title = %q, want %q (cross-credential update leaked)", got.Title, "t")
	}
}

func TestDeleteNoteCrossCredentialNotFound(t *testing.T) {
	s, _ := openTestStore(t)
	n, err := s.CreateNote(context.Background(), cred("alice"), "t", "c", "cat")
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	if err := s.DeleteNote(context.Background(), cred("bob"), n.ID); err != sql.ErrNoRows {
		t.Fatalf("DeleteNote cross-credential err = %v, want sql.ErrNoRows", err)
	}
	if _, err := s.GetNote(context.Background(), cred("alice"), n.ID); err != nil {
		t.Fatalf("note should still exist for alice: %v", err)
	}
	if err := s.DeleteNote(context.Background(), cred("alice"), n.ID); err != nil {
		t.Fatalf("DeleteNote owner err = %v, want nil", err)
	}
}

func TestFavoriteRoundTrips(t *testing.T) {
	s, _ := openTestStore(t)
	n, err := s.CreateNote(context.Background(), cred("alice"), "t", "c", "")
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}

	fav := true
	upd, err := s.UpdateNote(context.Background(), cred("alice"), n.ID, nil, nil, nil, &fav)
	if err != nil {
		t.Fatalf("UpdateNote favorite: %v", err)
	}
	if !upd.Favorite {
		t.Fatalf("updated favorite = false, want true")
	}

	got, err := s.GetNote(context.Background(), cred("alice"), n.ID)
	if err != nil {
		t.Fatalf("GetNote: %v", err)
	}
	if !got.Favorite {
		t.Fatalf("round-tripped favorite = false, want true")
	}
}

func TestSettingsIsolatedPerCredential(t *testing.T) {
	s, _ := openTestStore(t)
	if _, err := s.UpdateSettings(context.Background(), cred("alice"), Settings{"notesPath": "AliceNotes"}); err != nil {
		t.Fatalf("UpdateSettings alice: %v", err)
	}
	bob, err := s.GetSettings(context.Background(), cred("bob"))
	if err != nil {
		t.Fatalf("GetSettings bob: %v", err)
	}
	if bob["notesPath"] != "Notes" {
		t.Fatalf("bob notesPath = %q, want default %q", bob["notesPath"], "Notes")
	}
	alice, err := s.GetSettings(context.Background(), cred("alice"))
	if err != nil {
		t.Fatalf("GetSettings alice: %v", err)
	}
	if alice["notesPath"] != "AliceNotes" {
		t.Fatalf("alice notesPath = %q, want %q", alice["notesPath"], "AliceNotes")
	}
}

func TestSettingsLazyDefaults(t *testing.T) {
	s, _ := openTestStore(t)
	got, err := s.GetSettings(context.Background(), cred("user-c"))
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if got["notesPath"] != "Notes" || got["fileSuffix"] != ".md" {
		t.Fatalf("lazy defaults = %v, want notesPath=Notes fileSuffix=.md", got)
	}
}
