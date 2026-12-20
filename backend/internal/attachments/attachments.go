// Package attachments stores note attachments as files in the user's own
// OpenCloud space (via WebDAV), keyed by note id. The Nextcloud Notes API v1.4
// has no listing endpoint: clients discover attachments from the note content,
// so this package only exposes save, open and delete-by-note. Storage is keyed
// by note id (not by category), which makes the returned path
// category-independent and lets note deletion remove its attachments, matching
// the file-backed behaviour of real Nextcloud.
package attachments

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"

	"git.opencloud.example.com/gnacho/ocnotes/backend/internal/store"
	"git.opencloud.example.com/gnacho/ocnotes/backend/internal/webdav"
)

const maxAttachmentBytes = 32 << 20 // 32 MiB

// MaxAttachmentBytes is the per-attachment size cap, exported for the API
// layer's request-body limit (file cap plus a small multipart overhead).
const MaxAttachmentBytes = maxAttachmentBytes

var (
	// ErrTooLarge is returned by Save when the attachment exceeds the cap.
	ErrTooLarge = errors.New("attachment too large")
	// ErrInvalidPath is returned when a name or API path is not acceptable.
	ErrInvalidPath = errors.New("invalid attachment path")
)

// Store persists attachments under .attachments.<noteID>/<name> in the caller's
// own OpenCloud space, using the note store's own per-request session.
type Store struct {
	notes *store.Store
	log   *slog.Logger
}

// New builds an attachment store backed by the note store's WebDAV session.
func New(notes *store.Store, log *slog.Logger) *Store {
	return &Store{notes: notes, log: log}
}

// Save sanitizes filename, de-duplicates it, writes the content and returns the
// category-independent API path .attachments.<noteID>/<storedName>.
func (s *Store) Save(ctx context.Context, cred webdav.Credential, noteID int64, filename string, r io.Reader) (string, error) {
	base := filepath.Base(filename)
	if base == "" || base == "." || base == ".." {
		return "", ErrInvalidPath
	}

	dir := fmt.Sprintf(".attachments.%d", noteID)

	sess, err := s.notes.Session(ctx, cred)
	if err != nil {
		return "", err
	}
	if err := sess.Client.Mkcol(ctx, dir, cred); err != nil {
		return "", err
	}

	data, err := io.ReadAll(io.LimitReader(r, maxAttachmentBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxAttachmentBytes {
		return "", ErrTooLarge
	}

	storedName := s.dedupName(ctx, sess, cred, dir, base)
	if _, err := sess.Client.Put(ctx, dir+"/"+storedName, cred, data); err != nil {
		return "", err
	}

	return fmt.Sprintf(".attachments.%d/%s", noteID, storedName), nil
}

// dedupName returns base, or " (n)" inserted before the extension, until a
// free slot is found. It mirrors Nextcloud 6.1+ (names are kept, not randomised).
func (s *Store) dedupName(ctx context.Context, sess *store.Session, cred webdav.Credential, dir, base string) string {
	name, ext := base, ""
	if i := strings.LastIndexByte(base, '.'); i > 0 {
		name, ext = base[:i], base[i:]
	} else if i := strings.LastIndexByte(base, '.'); i == 0 {
		// Leading dot: the whole thing is the extension (hidden file).
		name, ext = "", base
	}
	if name == "" {
		name = "file"
	}
	candidate := base
	for n := 1; s.exists(ctx, sess, cred, dir+"/"+candidate); n++ {
		candidate = fmt.Sprintf("%s (%d)%s", name, n, ext)
	}
	return candidate
}

func (s *Store) exists(ctx context.Context, sess *store.Session, cred webdav.Credential, path string) bool {
	_, err := sess.Client.Stat(ctx, path, cred)
	return err == nil
}

// Open validates apiPath against the exact form .attachments.<noteID>/<base>
// (single element, no "/", no "..") and downloads the file. It returns the
// file size and a content type detected from the bytes.
func (s *Store) Open(ctx context.Context, cred webdav.Credential, noteID int64, apiPath string) (io.ReadCloser, int64, string, error) {
	prefix := fmt.Sprintf(".attachments.%d/", noteID)
	rest, ok := strings.CutPrefix(apiPath, prefix)
	if !ok {
		return nil, 0, "", ErrInvalidPath
	}
	base := filepath.Base(rest)
	if base == "" || base == "." || base == ".." || base != rest || strings.Contains(rest, "/") {
		return nil, 0, "", ErrInvalidPath
	}

	sess, err := s.notes.Session(ctx, cred)
	if err != nil {
		return nil, 0, "", err
	}

	data, _, err := sess.Client.Get(ctx, fmt.Sprintf(".attachments.%d/%s", noteID, base), cred)
	if err != nil {
		return nil, 0, "", err
	}

	ct := "application/octet-stream"
	if len(data) > 0 {
		ct = http.DetectContentType(data)
	}

	return io.NopCloser(bytes.NewReader(data)), int64(len(data)), ct, nil
}

// DeleteNote removes the .attachments.<noteID> collection, returning nil if it
// does not exist.
func (s *Store) DeleteNote(ctx context.Context, cred webdav.Credential, noteID int64) error {
	sess, err := s.notes.Session(ctx, cred)
	if err != nil {
		return err
	}
	return sess.Client.Delete(ctx, fmt.Sprintf(".attachments.%d", noteID), cred)
}
