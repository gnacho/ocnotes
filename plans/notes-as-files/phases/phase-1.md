---
type: planning
entity: phase
plan: "notes-as-files"
phase: 1
status: completed
created: "2026-12-20"
updated: "2026-12-20"
---

# Phase 1: WebDAV-backed store

> Part of [notes-as-files](../plan.md)

## Objective

Replace the SQLite content store in `backend/internal/store` with a WebDAV-backed one (notes + attachments as real files in the user's OpenCloud space, plus a small local id/favorite index), keeping the Notes API v1.4 wire contract byte-for-byte identical. No production deploy in this phase; prod keeps running on the current SQLite store until Phase 2.

## Scope

### Includes

- A WebDAV client wrapper for the backend (PROPFIND/PUT/GET/DELETE/MKCOL/MOVE against `{OpenCloud}/dav/spaces/{driveId}/Notes/...`), authenticated with the same per-request Basic/Bearer credential already validated against Graph `/me`.
- Note CRUD mapped to real files: category = folder, title = filename, content = file body (pure markdown, no front-matter).
- Local id/favorite index (id int64 <-> WebDAV path, favorite bool), replacing the `notes`/`settings` user-scoped tables. No note content stored in this index.
- Attachments moved from ocnotes' own data dir to the same WebDAV space (`.attachments.<id>/<name>`), same upload/download/dedupe/traversal-guard behavior as today.
- `etag`/`If-Match`, `pruneBefore` (stub vs full), `favorite` (bool and `1|0`), `readonly` keep exact current wire behavior, now backed by WebDAV's `getetag`/`getlastmodified` instead of SQLite columns.
- Removal of `OCNOTES_OWNER` and the `user` column based scoping; isolation becomes "whichever space the caller's own credential can reach".
- Backend test suite ported/adapted to the new store (unit tests against a WebDAV test double; no change to the HTTP handler tests' expectations).

### Excludes

- Migrating the real 4 production notes (Phase 2).
- Deploying to CT 4125 (Phase 2).
- Any change to `extension/`, `ocnotes-android` or Iotas.

## Prerequisites

- [ ] Issue #75 open (done).

## Deliverables

- [ ] `backend/internal/webdav` (or similar): thin WebDAV client used by the store.
- [ ] `backend/internal/store` rewritten to use WebDAV for note/attachment content and a lightweight local index for id/favorite.
- [ ] Updated/added Go tests covering CRUD, `If-Match`, `pruneBefore` stub/full, favorite, attachments, all green.
- [ ] `go build ./...`, `go vet ./...`, `go test ./...` green locally, matching the repo's existing CI gate.

## Acceptance Criteria

- [ ] A note created via the API ends up as a real `.md` file in the test OpenCloud space, in the right category folder.
- [ ] `If-Match` with a stale etag still returns 412, with the real WebDAV etag.
- [ ] `pruneBefore` still returns stubs for unchanged notes and full notes for changed ones, verified against the new store.
- [ ] Favorite set via `PUT favorite=1` persists in the local index and round-trips correctly on `GET`.
- [ ] Deleting a note removes its file and its `.attachments.<id>/` folder from WebDAV.
- [ ] No behavior change observable from the HTTP contract (existing `internal/api` tests pass unmodified, or with equivalent intent if the storage mock changes).

## Dependencies on Other Phases

| Phase | Relationship | Notes |
|-------|-------------|-------|
| 2 | blocks | Phase 2 cannot start migrating real data until this phase's store is tested and merged |

## Notes

- Favorite cannot be a native WebDAV property on this OpenCloud version (`PROPPATCH oc:favorite` verified 403). It lives in the local index, not in file content.
- Auth reuse (same credential forwarded to WebDAV) removes the need for `OCNOTES_OWNER` entirely; this is a simplification, not a new requirement to design around.
