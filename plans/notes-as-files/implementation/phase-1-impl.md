---
type: planning
entity: implementation-plan
plan: "notes-as-files"
phase: 1
status: draft
created: "2026-12-20"
updated: "2026-12-20"
---

# Implementation Plan: Phase 1 - WebDAV-backed store

> Implements [Phase 1](../phases/phase-1.md) of [notes-as-files](../plan.md)

## Approach

Replace the SQLite content store in `backend/internal/store` with one backed by the already-written `backend/internal/webdav` client, keeping every method the HTTP layer (`backend/internal/api/server.go`) calls unchanged in spirit (same `Note`/`Settings` shapes, same wire behavior), while changing their *scoping* key from a `user` string to the caller's own forwarded credential.

Per call, the store discovers the caller's personal OpenCloud space via `webdav.DiscoverPersonalSpace` (Graph `/me/drive`, called with the same `Authorization` header the client sent to ocnotes), derives a `webdav.Client` scoped to `<personalSpace>/<notesPath>` (where `notesPath` is the existing, previously-cosmetic `notesPath` setting, now operationally the WebDAV root), and maps note CRUD onto real files: category = folder, title+`fileSuffix` = filename, content = file body. A small local SQLite table (`notes_index`, reusing the existing embedded-migration machinery in `migrate.go`) keeps `id int64 <-> relative WebDAV path` plus `favorite bool`, scoped by the discovered personal-space URL instead of a graph user id - this is the only thing that still needs persistence, since etag/modified are always read live from WebDAV and content is never cached. `ListNotes` walks the WebDAV tree (PROPFIND, recursing into category folders, skipping any folder named like `.attachments.*`) instead of running one SQL query, per the plan's own accepted trade-off.

Attachments move from local disk to the same WebDAV space by reusing the note store's own space-discovery (`Store.Session`), not duplicating it: `backend/internal/attachments` now depends on `*store.Store` for a scoped `webdav.Client` and keeps its existing `.attachments.<id>/<name>` convention, size cap, de-dupe and traversal-guard logic, swapping only the disk I/O calls for WebDAV `Put`/`Get`/`Delete`/`Mkcol`.

`backend/internal/api/server.go` keeps `currentUser(r)` (still used for display purposes) and adds one small helper that reads the raw `Authorization` header directly off the already-available `*http.Request` (no new context key or middleware change needed - the header survives `authenticate()` unmodified on `r`), threading `r.Context()` + that credential into every store/attachments call instead of `currentUser(r)`.

`OCNOTES_OWNER` and its SQLite `user`-column backfill are removed outright (per the gated requirement), since nothing in the new design ever produces an "unowned" row that needs backfilling.

A new, test-only `backend/internal/webdavtest` package provides a single shared WebDAV+Graph test double (an `httptest.Server` backed by an in-memory per-space file tree), used by `store`, `attachments` and `api` tests so the real `webdav.Client` code is exercised without a live OpenCloud instance - this is the one new piece of infrastructure in this phase, and it is directly required by the gated scope text ("unit tests against a WebDAV test double").

## Affected Modules

| Module | Change Type | Description |
|--------|-------------|--------------|
| `backend/internal/store/notes.go` | modify | Store rewritten: WebDAV-backed CRUD, local `notes_index`, settings re-keyed by discovered space |
| `backend/internal/store/store.go` | delete | `scanNote`/`dbRowScanner` become dead once no SQL query scans note content |
| `backend/internal/store/migrate.go` | modify | Remove `backfill()` and the `owner` parameter; migrations 001/002 stay untouched |
| `backend/internal/store/migrations/003_webdav_index.sql` | create | Adds the `notes_index` table (id/space/path/favorite) |
| `backend/internal/store/store_test.go` | modify | Rewritten against `webdavtest`; cross-user tests become cross-credential tests |
| `backend/internal/store/migrate_test.go` | modify | Drop obsolete backfill tests; adapt `Open()` call sites; add a migration-003 safety test |
| `backend/internal/attachments/attachments.go` | modify | WebDAV-backed via `*store.Store.Session`, same public behavior |
| `backend/internal/attachments/attachments_test.go` | modify | Rewritten against a `webdavtest`-backed `*store.Store` |
| `backend/internal/webdavtest` | create | Shared WebDAV+Graph test double used by `store`/`attachments`/`api` tests |
| `backend/internal/api/server.go` | modify | Thread `ctx`+credential into store/attachments call sites |
| `backend/internal/api/server_test.go` | modify | Setup plumbing adapted to the new `Store`/credential; assertions unchanged |
| `backend/internal/config/config.go` | modify | Remove `Owner`/`OCNOTES_OWNER` |
| `backend/main.go` | modify | Updated wiring for the new `store.Open`/`attachments.New` signatures |

## Required Context

| File | Why |
|------|-----|
| `backend/internal/store/notes.go` | Current `Store`/`Note` shape, exact etag/favorite/settings semantics being replaced |
| `backend/internal/store/store.go`, `migrate.go`, `migrate_test.go`, `store_test.go` | Migration machinery (`PRAGMA user_version`, embedded SQL, pre-migration backup) to extend for `notes_index`; existing test patterns |
| `backend/internal/api/server.go`, `server_test.go` | Every call site of `store.Store`/`attachments.Store` methods; exact `If-Match`/`pruneBefore`/`favorite`/`readonly` wire handling that must stay byte-for-byte identical |
| `backend/internal/auth/auth.go` | How `currentUser`/`ShadowUser` is derived; confirms the raw `Authorization` header is still available on `r` after `authenticate()` |
| `backend/internal/config/config.go`, `backend/main.go` | Current env-based config and wiring order (`store.Open` before `attachments.New` before `api.NewServer`) |
| `backend/internal/attachments/attachments.go`, `attachments_test.go` | Current disk-backed convention (`.attachments.<id>/<name>`, size cap, traversal guard, de-dupe) to preserve behaviorally |
| `backend/internal/webdav/webdav.go` | Already-written WebDAV client (`Propfind`/`Stat`/`Get`/`Put`/`Delete`/`Mkcol`/`Move`, `Credential`, `DiscoverPersonalSpace`) - treated as given, not redesigned |
| `backend/internal/store/migrations/001_initial.sql`, `002_multiuser.sql` | Historical schema that must stay untouched (an already-migrated real database only re-applies versions greater than its current `PRAGMA user_version`) |

## Implementation Steps

### Step 1: Add the local index migration and remove the OCNOTES_OWNER backfill

- **What**: Add `backend/internal/store/migrations/003_webdav_index.sql` creating `notes_index(id INTEGER PRIMARY KEY AUTOINCREMENT, space TEXT NOT NULL, path TEXT NOT NULL, favorite INTEGER NOT NULL DEFAULT 0, UNIQUE(space, path))` plus an index on `space`. In `migrate.go`, remove `backfill()` and drop the `owner` parameter from `migrate()` (and its caller in `Open()`).
- **Where**: `backend/internal/store/migrations/003_webdav_index.sql` (new), `backend/internal/store/migrate.go`
- **Authorized By**: Plan requirement "A small local index keeps `id` (int64, stable) <-> WebDAV path, plus `favorite` (bool)"; Phase requirement "Removal of `OCNOTES_OWNER` and the `user` column based scoping"
- **Why**: The local index is new persisted state, and the existing embedded-migration + pre-migration-backup machinery in `migrate.go` already provides exactly what it needs (versioning, WAL, a verified backup before any schema change) - reusing it is simpler than inventing a second persistence mechanism. `backfill()` only existed to assign an owner to rows left without a `user` value during the 001->002 transition; nothing in the new design ever produces such a row (WebDAV's own per-credential space replaces that scoping), so keeping it would be dead code.
- **Considerations**: Migrations 001/002 are left byte-for-byte unchanged - editing already-shipped migration content has no effect on a database that already recorded a higher `PRAGMA user_version`, and the files must stay an accurate record of what such a database actually has.

### Step 2: Shared WebDAV+Graph test double

- **What**: Add `backend/internal/webdavtest`, an `httptest.Server`-backed fake that serves `GET .../drive` (returning a `root.webDavUrl` derived from the request's `Authorization` header, so distinct credentials get distinct isolated spaces) and PROPFIND/PUT/GET/DELETE/MKCOL/MOVE under that space's path, backed by an in-memory, mutex-guarded directory tree. PROPFIND responses are real WebDAV multistatus XML (`getetag`, `getlastmodified`, `resourcetype`, `oc:favorite`) so the already-written `webdav.Client` parsing code runs for real.
- **Where**: `backend/internal/webdavtest/fake.go` (new)
- **Authorized By**: Phase Includes: "Backend test suite ported/adapted to the new store (unit tests against a WebDAV test double; no change to the HTTP handler tests' expectations)"
- **Why**: `store`, `attachments` and `api` tests all need a realistic WebDAV+Graph backend to exercise the real client code without a live OpenCloud instance. A single shared package avoids re-implementing the same fake three times across three different test packages.
- **Considerations**: Lives in a non-`_test.go` file so the three test packages can import it, but it is only ever imported from test code; it adds no production dependency.

### Step 3: Rewrite the Store

- **What**: Replace the SQLite-content implementation in `notes.go` with: `Open(dataDir, graphURL string, httpClient *http.Client) (*Store, error)` (opens the local index DB through the same `migrate()` call, keeps `driveGraphURL = strings.TrimRight(graphURL, "/") + "/drive"`); an internal `session(ctx, cred) (*websession, error)` that discovers the caller's personal space (`webdav.DiscoverPersonalSpace`), reads/lazily-seeds the `notesPath`/`fileSuffix` settings for that space, and returns a `webdav.Client` scoped to `<personalSpace>/<notesPath>` together with the resolved `space` key and `fileSuffix`; `CreateNote`/`GetNote`/`ListNotes`/`UpdateNote`/`DeleteNote` rewritten against that session (file path = category segments + title + suffix; each category segment is `Mkcol`'d in order before `Put`/`Move`; `ListNotes` walks the tree with recursive Depth-1 PROPFIND, skipping any collection named like `.attachments.*`; a WebDAV not-found maps to `sql.ErrNoRows`, matching today's cross-user-not-found behavior for a space mismatch too). `GetSettings`/`UpdateSettings` keep their existing SQL bodies, just re-keyed on the resolved `space` string instead of `user`. Drop `SetFavorite` (no HTTP handler calls it; favorite changes flow only through `UpdateNote`'s `favorite *bool` parameter). Drop the now-unused `modified int64` parameter from `CreateNote`/`UpdateNote` and the unused `exclude []string` parameter from `ListNotes` (neither does anything useful once etag/modified are always read live from WebDAV). Delete `store.go` (its `scanNote`/`dbRowScanner` helpers scanned the old `notes` table and have no remaining caller).
- **Where**: `backend/internal/store/notes.go`, `backend/internal/store/store.go` (deleted)
- **Authorized By**: Phase Includes ("WebDAV client wrapper... Note CRUD mapped to real files: category = folder, title = filename... Local id/favorite index... `etag`/`If-Match`, `pruneBefore`... `favorite`... `readonly` keep exact current wire behavior"); Plan Guiding Decisions (content+category on WebDAV, auth reuse, favorite not WebDAV-writable, etag/modified read live, no content caching); Acceptance Criteria 1, 3, 4, 6
- **Why**: This is the actual storage-backend swap the phase exists for; the `Note`/`Settings` shapes the HTTP layer already serializes must stay identical so the wire contract does not move.
- **Considerations**: `.attachments.<id>` folders live next to notes under the same `notesPath` root (Step 4), so the tree walk must exclude them or attachment binaries would be read as note content and corrupt category depth.

### Step 4: Rework attachments onto WebDAV via the Store's session

- **What**: Change `attachments.New(dataDir, log)` to `attachments.New(notes *store.Store, log *slog.Logger) *Store` (drop the error return - there is nothing left to fail at construction). `Save`/`Open`/`DeleteNote` take `(ctx, cred, noteID, ...)`, call `notes.Session(ctx, cred)` for a scoped client, and operate on `.attachments.<id>/<name>` under that session's root: `Save` `Mkcol`s the `.attachments.<id>` folder, de-duplicates the stored name via repeated `Stat` calls (replacing the `os.Stat`-based `exists()` helper), reads the body into memory under the existing `maxAttachmentBytes` cap, then `Put`s it; `Open` `Get`s the file and detects content type from the downloaded bytes (no more custom prefix-replaying reader, since `webdav.Client.Get` already buffers the full content); `DeleteNote` issues one `Delete` on the `.attachments.<id>` collection (WebDAV `DELETE` on a collection removes its contents, and the client's `Delete` is already documented as a no-op on a missing path).
- **Where**: `backend/internal/attachments/attachments.go`
- **Authorized By**: Phase Includes: "Attachments moved from ocnotes' own data dir to the same WebDAV space (`.attachments.<id>/<name>`), same upload/download/dedupe/traversal-guard behavior as today"; Acceptance Criterion 5
- **Why**: Exporting and reusing `Store.Session` lets attachments reuse the exact same space-discovery and settings logic the note store already needs, instead of a second, duplicate Graph-discovery path.
- **Considerations**: Filename sanitisation (`filepath.Base`, rejecting `""`/`.`/`..`) and the `.attachments.<id>/<name>` API-path validation in `Open` are pure string logic with no filesystem dependency and stay unchanged.

### Step 5: Export Store.Session, thread the credential through the API layer

- **What**: Export `type Session struct { Client *webdav.Client; Space string; FileSuffix string }` and `func (s *Store) Session(ctx context.Context, cred webdav.Credential) (*Session, error)` from the store package (the internal `session` from Step 3 becomes this exported method, used directly by `attachments.go`). In `server.go`, add `func credential(r *http.Request) webdav.Credential { return webdav.Credential{Authorization: r.Header.Get("Authorization")} }` and pass `r.Context()` + `credential(r)` into every `s.store.*`/`s.attachments.*` call site in place of the `user string` argument. Remove the `now := time.Now().Unix()` locals in `handleCreateNote`/`handleUpdateNote` whose only remaining use was the now-removed `modified` store parameter.
- **Where**: `backend/internal/api/server.go`
- **Authorized By**: Plan requirement "Multi-user isolation is enforced by OpenCloud's own per-request credential/permissions"; Guiding Decision "the backend calls WebDAV with the same Basic/Bearer credential the client already sent to ocnotes for that request"
- **Why**: WebDAV needs the raw forwarded `Authorization` header, not the validated `ShadowUser`; that header is already present on every `*http.Request` the handlers receive (nothing strips it in `authenticate()`), so reading it directly needs no new context key or middleware change.
- **Considerations**: `currentUser(r)` stays as-is - it is still used by `handleUserInfo`'s display name and is unrelated to store scoping now.

### Step 6: Update config and main.go wiring

- **What**: Remove the `Owner` field and the `OCNOTES_OWNER` read from `Config`/`Load()`. Update `main.go`: `store.Open(cfg.DataDir, cfg.GraphURL, nil)` and `attachments.New(dbStore, slog.Default())` (no error check for the latter); `api.NewServer(...)` call is otherwise unchanged.
- **Where**: `backend/internal/config/config.go`, `backend/main.go`
- **Authorized By**: Phase requirement "Removal of `OCNOTES_OWNER` and the `user` column based scoping"
- **Why**: `OCNOTES_OWNER` only existed to backfill the SQLite `user` column, which Step 1 removes the only remaining use of.
- **Considerations**: N/A

### Step 7: Port/adapt the backend test suite

- **What**: In `migrate_test.go`, remove `TestMigrateBackfillsLegacyRows` and `TestMigrateFailsFastWithoutOwner` (both assert the removed backfill), adapt `TestFreshDatabaseReachesLatestVersion`/`TestSecondOpenIsNoOp` to the new `Open` signature, and add one test that applies migration 003 to a raw database seeded with the historical 001+002 schema (reusing the existing `legacySchema`/`openRawDB` fixtures), asserting `notes_index` now exists and the old `notes`/`settings` rows are left untouched. Rewrite `store_test.go` against `webdavtest`: a created note ends up as a real file at the expected path (Acceptance Criterion 1), cross-credential isolation (replacing the old cross-user tests), favorite persisting through `UpdateNote`, and settings lazy-defaults/isolation per credential. Rewrite `attachments_test.go` against a `*store.Store` built on `webdavtest` (Save/Open/de-dupe/traversal-guard/size-cap/`DeleteNote`, same assertions, now WebDAV-backed). Adapt `server_test.go`'s `newTestServer`/`authedRequest` to build the fake double, open the `Store` against it, and set a matching `Authorization` header on test requests so handler-level store calls resolve the same space the test's direct `s.store.CreateNote` setup calls used.
- **Where**: `backend/internal/store/migrate_test.go`, `backend/internal/store/store_test.go`, `backend/internal/attachments/attachments_test.go`, `backend/internal/api/server_test.go`
- **Authorized By**: Phase Includes: "Backend test suite ported/adapted to the new store... no change to the HTTP handler tests' expectations"; Deliverable "Updated/added Go tests covering CRUD, `If-Match`, `pruneBefore` stub/full, favorite, attachments, all green"; Acceptance Criteria 2, 5, 6
- **Why**: These tests are what makes "WebDAV-backed store... fully tested locally" (Phase Objective) verifiable without a real OpenCloud instance, since Phase 1 explicitly excludes any production deploy.
- **Considerations**: Keep `server_test.go`'s existing assertions (`TestUpdateNoteFavorite`, `TestUpdateNoteIfMatchMismatch`, `TestReadonlyPresent`, `TestPruneBeforeReturnsStubs`, capabilities tests) intact; only their setup plumbing changes.

## Testing Plan

**Primary Verify Command**: `go test ./...` (run from `backend/`)

## Reality Check

- Informational, non-blocking: `notesPath`/`fileSuffix` were purely cosmetic settings before this phase (the SQLite store never used them to decide where content lived). They now become operationally meaningful (the WebDAV root), and indexed note paths are stored relative to whatever `notesPath` was in effect when the file was last written there. If a user changes `notesPath` after creating notes, those notes become unreachable until it is reverted. No Phase 1 Acceptance Criterion covers this, and the plan's own scope-bounding assumptions do not ask for it, so no mitigation is implemented here; flagging it only so the primary is aware this is a new (not regressed) limitation.
