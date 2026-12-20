-- 003_webdav_index: local id/favorite index for the WebDAV-backed store. It
-- maps a stable int64 id to a WebDAV path (relative to the notes folder root)
-- and the favorite flag, scoped by the caller's discovered personal-space URL.
-- It holds no note content (content and etag/modified live in the WebDAV file).
CREATE TABLE notes_index (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    space TEXT NOT NULL,
    path TEXT NOT NULL,
    favorite INTEGER NOT NULL DEFAULT 0,
    UNIQUE(space, path)
);

CREATE INDEX IF NOT EXISTS idx_notes_index_space ON notes_index(space);
