package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"git.opencloud.example.com/gnacho/ocnotes/backend/internal/webdav"

	_ "modernc.org/sqlite"
)

type Note struct {
	ID       int64  `json:"id"`
	Etag     string `json:"etag"`
	Readonly bool   `json:"readonly"`
	Modified int64  `json:"modified"`
	Title    string `json:"title"`
	Category string `json:"category"`
	Content  string `json:"content"`
	Favorite bool   `json:"favorite"`
}

type Store struct {
	db            *sql.DB
	driveGraphURL string
	httpClient    *http.Client
}

type Settings map[string]string

// Session is a WebDAV client scoped to one caller's personal Notes folder,
// together with the resolved space key and file suffix used to derive file
// names. It is produced per request from the caller's forwarded credential.
type Session struct {
	Client     *webdav.Client
	Space      string
	FileSuffix string
}

func Open(dataDir, graphURL string, httpClient *http.Client) (*Store, error) {
	path := filepath.Join(dataDir, "notes.db")
	if err := os.MkdirAll(dataDir, 0750); err != nil {
		return nil, fmt.Errorf("mkdir: %w", err)
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open: %w", err)
	}
	db.SetMaxOpenConns(1)
	_, _ = db.Exec("PRAGMA journal_mode=WAL")
	db.Exec("PRAGMA synchronous=NORMAL")
	db.Exec("PRAGMA foreign_keys=ON")
	db.Exec("PRAGMA busy_timeout=5000")

	if err := migrate(db, path); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}

	if httpClient == nil {
		httpClient = http.DefaultClient
	}

	return &Store{
		db:            db,
		driveGraphURL: strings.TrimRight(graphURL, "/") + "/drive",
		httpClient:    httpClient,
	}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

// Session discovers the caller's personal OpenCloud space (via Graph /me/drive,
// using the same forwarded credential), resolves the notes folder root and file
// suffix for that space (seeding per-space defaults on first use), and returns a
// WebDAV client scoped to that root.
func (s *Store) Session(ctx context.Context, cred webdav.Credential) (*Session, error) {
	space, err := s.discoverSpace(ctx, cred)
	if err != nil {
		return nil, err
	}

	settings, err := s.getSettings(space)
	if err != nil {
		return nil, err
	}

	notesPath := settings["notesPath"]
	fileSuffix := settings["fileSuffix"]

	base := strings.TrimRight(space, "/")
	if p := strings.Trim(notesPath, "/"); p != "" {
		base += "/" + p
	}

	return &Session{
		Client:     webdav.NewClient(base, s.httpClient),
		Space:      space,
		FileSuffix: fileSuffix,
	}, nil
}

func (s *Store) CreateNote(ctx context.Context, cred webdav.Credential, title, content, category string) (*Note, error) {
	sess, err := s.Session(ctx, cred)
	if err != nil {
		return nil, err
	}

	path := notePath(category, title, sess.FileSuffix)
	if err := ensureDir(ctx, sess.Client, cred, category); err != nil {
		return nil, err
	}

	res, err := sess.Client.Put(ctx, path, cred, []byte(content))
	if err != nil {
		return nil, err
	}

	id, err := s.indexForPath(sess.Space, path)
	if err != nil {
		return nil, err
	}

	return &Note{
		ID:       id,
		Etag:     res.ETag,
		Modified: res.Modified.Unix(),
		Title:    title,
		Category: category,
		Content:  content,
		Favorite: false,
	}, nil
}

func (s *Store) GetNote(ctx context.Context, cred webdav.Credential, id int64) (*Note, error) {
	sess, err := s.Session(ctx, cred)
	if err != nil {
		return nil, err
	}

	var path string
	var favInt int
	err = s.db.QueryRow(
		`SELECT path, favorite FROM notes_index WHERE id=? AND space=?`, id, sess.Space,
	).Scan(&path, &favInt)
	if err == sql.ErrNoRows {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}

	data, res, err := sess.Client.Get(ctx, path, cred)
	if err != nil {
		if isWebdavNotFound(err) {
			return nil, sql.ErrNoRows
		}
		return nil, err
	}

	title, category := noteTitleAndCategory(path, sess.FileSuffix)
	return &Note{
		ID:       id,
		Etag:     res.ETag,
		Modified: res.Modified.Unix(),
		Title:    title,
		Category: category,
		Content:  string(data),
		Favorite: favInt == 1,
	}, nil
}

func (s *Store) ListNotes(ctx context.Context, cred webdav.Credential, category string, limit int, pruneBefore int64) ([]Note, error) {
	sess, err := s.Session(ctx, cred)
	if err != nil {
		return nil, err
	}

	var files []webdav.Resource
	if category != "" {
		files, err = collectNoteFiles(ctx, sess.Client, cred, category, false)
	} else {
		files, err = collectNoteFiles(ctx, sess.Client, cred, "", true)
	}
	if err != nil {
		return nil, err
	}

	notes := make([]Note, 0, len(files))
	for _, f := range files {
		n, err := s.noteFromResource(ctx, sess, cred, f)
		if err != nil {
			return nil, err
		}
		notes = append(notes, n)
	}

	sort.SliceStable(notes, func(i, j int) bool {
		if notes[i].Favorite != notes[j].Favorite {
			return notes[i].Favorite
		}
		return notes[i].Modified > notes[j].Modified
	})

	if limit > 0 && len(notes) > limit {
		notes = notes[:limit]
	}

	return notes, nil
}

func (s *Store) UpdateNote(ctx context.Context, cred webdav.Credential, id int64, title, content, category *string, favorite *bool) (*Note, error) {
	sess, err := s.Session(ctx, cred)
	if err != nil {
		return nil, err
	}

	existing, err := s.GetNote(ctx, cred, id)
	if err != nil {
		return nil, err
	}

	newTitle := existing.Title
	if title != nil {
		newTitle = *title
	}
	newCategory := existing.Category
	if category != nil {
		newCategory = *category
	}
	newContent := existing.Content
	if content != nil {
		newContent = *content
	}

	oldPath := notePath(existing.Category, existing.Title, sess.FileSuffix)
	newPath := notePath(newCategory, newTitle, sess.FileSuffix)

	if newPath != oldPath {
		if err := ensureDir(ctx, sess.Client, cred, newCategory); err != nil {
			return nil, err
		}
		if err := sess.Client.Move(ctx, oldPath, newPath, cred, true); err != nil {
			return nil, err
		}
		if _, err := s.db.Exec(
			`UPDATE notes_index SET path=? WHERE id=? AND space=?`, newPath, id, sess.Space,
		); err != nil {
			return nil, err
		}
	}

	if content != nil {
		if _, err := sess.Client.Put(ctx, newPath, cred, []byte(newContent)); err != nil {
			return nil, err
		}
	}

	if favorite != nil {
		favInt := 0
		if *favorite {
			favInt = 1
		}
		if _, err := s.db.Exec(
			`UPDATE notes_index SET favorite=? WHERE id=? AND space=?`, favInt, id, sess.Space,
		); err != nil {
			return nil, err
		}
	}

	return s.GetNote(ctx, cred, id)
}

func (s *Store) DeleteNote(ctx context.Context, cred webdav.Credential, id int64) error {
	sess, err := s.Session(ctx, cred)
	if err != nil {
		return err
	}

	var path string
	err = s.db.QueryRow(
		`SELECT path FROM notes_index WHERE id=? AND space=?`, id, sess.Space,
	).Scan(&path)
	if err == sql.ErrNoRows {
		return sql.ErrNoRows
	}
	if err != nil {
		return err
	}

	if err := sess.Client.Delete(ctx, path, cred); err != nil {
		return err
	}

	_, err = s.db.Exec(`DELETE FROM notes_index WHERE id=?`, id)
	return err
}

// GetSettings resolves the caller's space and returns its settings, seeding
// per-space defaults on first read.
func (s *Store) GetSettings(ctx context.Context, cred webdav.Credential) (Settings, error) {
	space, err := s.discoverSpace(ctx, cred)
	if err != nil {
		return nil, err
	}
	return s.getSettings(space)
}

// UpdateSettings resolves the caller's space and merges newSettings into it.
func (s *Store) UpdateSettings(ctx context.Context, cred webdav.Credential, newSettings Settings) (Settings, error) {
	space, err := s.discoverSpace(ctx, cred)
	if err != nil {
		return nil, err
	}
	return s.updateSettings(space, newSettings)
}

func (s *Store) discoverSpace(ctx context.Context, cred webdav.Credential) (string, error) {
	return webdav.DiscoverPersonalSpace(ctx, s.driveGraphURL, cred, s.httpClient)
}

func (s *Store) getSettings(space string) (Settings, error) {
	settings := make(Settings)
	rows, err := s.db.Query(`SELECT key, value FROM settings WHERE user=?`, space)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		settings[key] = value
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Seed the per-space defaults lazily on first read.
	if len(settings) == 0 {
		defaults := Settings{"notesPath": "Notes", "fileSuffix": ".md"}
		for key, value := range defaults {
			if _, err := s.db.Exec(`INSERT OR REPLACE INTO settings (user, key, value) VALUES (?,?,?)`, space, key, value); err != nil {
				return nil, err
			}
		}
		return defaults, nil
	}
	return settings, nil
}

func (s *Store) updateSettings(space string, newSettings Settings) (Settings, error) {
	current, err := s.getSettings(space)
	if err != nil {
		return nil, err
	}

	for key, value := range newSettings {
		if value == "" {
			switch key {
			case "notesPath":
				value = "Notes"
			case "fileSuffix":
				value = ".md"
			default:
				value = ""
			}
		}
		current[key] = value
		_, err := s.db.Exec(`INSERT OR REPLACE INTO settings (user, key, value) VALUES (?,?,?)`, space, key, value)
		if err != nil {
			return nil, err
		}
	}

	return current, nil
}

// indexForPath returns the stable id and favorite flag for a WebDAV path,
// lazily indexing the path the first time it is seen (a file that exists in the
// user's own space but was not yet written through this store).
func (s *Store) indexForPath(space, path string) (int64, error) {
	var id int64
	err := s.db.QueryRow(
		`SELECT id FROM notes_index WHERE space=? AND path=?`, space, path,
	).Scan(&id)
	if err == sql.ErrNoRows {
		res, err := s.db.Exec(
			`INSERT INTO notes_index (space, path, favorite) VALUES (?,?,0)`, space, path,
		)
		if err != nil {
			return 0, err
		}
		return res.LastInsertId()
	}
	if err != nil {
		return 0, err
	}
	return id, nil
}

func (s *Store) noteFromResource(ctx context.Context, sess *Session, cred webdav.Credential, res webdav.Resource) (Note, error) {
	data, _, err := sess.Client.Get(ctx, res.Path, cred)
	if err != nil {
		return Note{}, err
	}

	id, err := s.indexForPath(sess.Space, res.Path)
	if err != nil {
		return Note{}, err
	}

	favInt, err := s.favorite(sess.Space, res.Path)
	if err != nil {
		return Note{}, err
	}

	title, category := noteTitleAndCategory(res.Path, sess.FileSuffix)
	return Note{
		ID:       id,
		Etag:     res.ETag,
		Modified: res.Modified.Unix(),
		Title:    title,
		Category: category,
		Content:  string(data),
		Favorite: favInt == 1,
	}, nil
}

// favorite returns the stored favorite flag for a path, defaulting to false for
// a path that was just lazily indexed.
func (s *Store) favorite(space, path string) (int, error) {
	var favInt int
	err := s.db.QueryRow(
		`SELECT favorite FROM notes_index WHERE space=? AND path=?`, space, path,
	).Scan(&favInt)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return favInt, nil
}

// notePath builds the WebDAV path (relative to the notes root) for a note:
// category segments then title+suffix.
func notePath(category, title, suffix string) string {
	var segs []string
	if category != "" {
		for _, seg := range strings.Split(category, "/") {
			seg = strings.TrimSpace(seg)
			if seg != "" {
				segs = append(segs, seg)
			}
		}
	}
	segs = append(segs, title+suffix)
	return strings.Join(segs, "/")
}

// noteTitleAndCategory splits a WebDAV path into its title (last segment minus
// the suffix) and category (parent segments, "" at the root).
func noteTitleAndCategory(p, suffix string) (title, category string) {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		category = p[:i]
		title = p[i+1:]
	} else {
		title = p
	}
	title = strings.TrimSuffix(title, suffix)
	return title, category
}

// ensureDir Mkcols each category segment in order. Mkcol is idempotent.
func ensureDir(ctx context.Context, cl *webdav.Client, cred webdav.Credential, category string) error {
	if category == "" {
		return nil
	}
	var cur string
	for _, seg := range strings.Split(category, "/") {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		if cur == "" {
			cur = seg
		} else {
			cur = cur + "/" + seg
		}
		if err := cl.Mkcol(ctx, cur, cred); err != nil {
			return err
		}
	}
	return nil
}

// collectNoteFiles walks the WebDAV tree under dir and returns the note files
// (non-collections), skipping .attachments.<id> folders. When recursive is
// false only the immediate children of dir are considered.
func collectNoteFiles(ctx context.Context, cl *webdav.Client, cred webdav.Credential, dir string, recursive bool) ([]webdav.Resource, error) {
	items, err := cl.Propfind(ctx, dir, "1", cred)
	if err != nil {
		if isWebdavNotFound(err) {
			return nil, nil
		}
		return nil, err
	}

	var files []webdav.Resource
	for _, it := range items {
		if it.IsCollection {
			if it.Path == dir {
				continue
			}
			if isAttachmentsFolder(it.Path) {
				continue
			}
			if recursive {
				sub, err := collectNoteFiles(ctx, cl, cred, it.Path, true)
				if err != nil {
					return nil, err
				}
				files = append(files, sub...)
			}
		} else {
			files = append(files, it)
		}
	}
	return files, nil
}

func isAttachmentsFolder(p string) bool {
	base := p
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		base = p[i+1:]
	}
	return strings.HasPrefix(base, ".attachments.")
}

func isWebdavNotFound(err error) bool {
	var nf *webdav.ErrNotFound
	return errors.As(err, &nf)
}
