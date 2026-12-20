---
type: planning
entity: plan
plan: "notes-as-files"
status: active
created: "2026-12-20"
updated: "2026-12-20"
---

# Plan: notes-as-files

## Problem / Context

Note content and metadata (title, category, favorite) live exclusively in `notes.db` (SQLite), a store private to the ocnotes daemon. The real Nextcloud Notes app stores notes as actual `.md` files inside the user's own storage (category = folder); ocnotes claims to be a drop-in of that API but diverges on this point: content is opaque to the user, not greppable, not backed up by the user's own OpenCloud backups, not editable outside ocnotes' clients.

Issue: https://github.com/gnacho/ocnotes/issues/75. Follows [#72](https://github.com/gnacho/ocnotes/issues/72) ("the notes are not files"), closed earlier the same day by [#73](https://github.com/gnacho/ocnotes/pull/73), which only documented the limitation in the README instead of fixing it. This plan is the actual fix; the README caveat added in #73 becomes false once Phase 2 ships and must be revised then.

## Target Outcome

Note content and attachments live as real files in the user's own OpenCloud space (via WebDAV), fully editable/readable/backed-up outside ocnotes. The Notes API v1.4 wire contract stays byte-for-byte unchanged, so Iotas, ocnotes-android and the web extension need zero client-side changes.

## Guiding Decisions & Constraints

- Content + category move to WebDAV; category = folder path (matches real Nextcloud Notes behavior). Files stay pure markdown, no embedded front-matter.
- Auth is reused: the backend calls WebDAV with the same Basic/Bearer credential the client already sent to ocnotes for that request. No separate service account, no `OCNOTES_OWNER` env.
- `oc:favorite` is read-only via WebDAV on this OpenCloud version (verified: `PROPPATCH` -> 403). Favorite is NOT storable as a WebDAV property here.
- The Notes API wire `id` must stay `int64` (verified in `backend/internal/store/notes.go:14` and the Android DTO `NoteDtos.kt:10`). OpenCloud's own fileid is a composite string, not usable directly as that `id`.
- `etag`/`modified` are read live from WebDAV's `getetag`/`getlastmodified`; no local caching of content hashes.

### Scope-Bounding Assumptions

- Production scale stays single-digit notes per user (verified: 4 notes in prod today). Listing by walking the WebDAV tree instead of one SQL query is an accepted trade-off at this scale, not optimized further.
- No change to the Notes API v1.4 wire contract is in scope; this plan is a storage-backend swap only.

## Requirements

### Functional

- [ ] Note CRUD (create/read/update/delete) backed by real files under `Notes/` in the user's own OpenCloud space via WebDAV, category = folder.
- [ ] A small local index keeps `id` (int64, stable) <-> WebDAV path, plus `favorite` (bool). It holds no note content.
- [ ] Attachments move from ocnotes' own data dir to the same WebDAV space, next to the note (`.attachments.<id>/<name>`, same convention as today).
- [ ] `etag`/`If-Match` concurrency, `pruneBefore` stub/full semantics, `favorite` (bool and `1|0`), `readonly` keep their exact current wire behavior.
- [ ] Multi-user isolation is enforced by OpenCloud's own per-request credential/permissions instead of the current `user` column + `OCNOTES_OWNER`.
- [ ] Migration script moves the 4 notes currently in prod `notes.db` into real WebDAV files without data loss.

### Non-Functional

- N/A beyond the accepted listing-latency trade-off already recorded above (no new NFR invented).

## Scope

### In Scope

- Backend store rewrite (`backend/internal/store`), attachments relocation, local id/favorite index, migration tooling, prod deploy on CT 4125, E2E validation against the 3 real clients (web extension, Iotas, ocnotes-android).

### Out of Scope

- Any change to the Notes API v1.4 wire contract or client code (extension/Android/Iotas).
- Making `favorite` a native OpenCloud WebDAV property (verified not writable here; out of scope to chase further).
- Performance work for listing at scale beyond what this personal deployment needs today.

## Definition of Done

- [ ] All existing backend tests pass against the new WebDAV-backed store (adapted where the storage layer is mocked).
- [ ] The 4 production notes are migrated with identical title/content/category/favorite, verified note-by-note.
- [ ] Web extension, Iotas and ocnotes-android all work unmodified against the new backend in production (verified E2E, not just "should work").
- [ ] Rollback path (old binary + `notes.db` backup) verified available before the production cutover.
- [ ] README's "the notes are not files" caveat (added in #73) is revised to match the new reality.
- [ ] Both phases closed with a merged PR each, referencing issue #75.

## Testing Strategy

- [ ] Backend: Go unit tests for the WebDAV-backed store (CRUD, `If-Match`/etag, `pruneBefore` stub/full, favorite index, attachments) against a local WebDAV test double or the real dev OpenCloud instance.
- [ ] Migration script: dry-run against a copy of prod `notes.db`, diffed note-by-note before touching the real space.
- [ ] Deploy: curl-level E2E against the real API (same pattern as the attachments E2E done for issue #6), plus Playwright E2E for the web extension (same harness as the trash feature, issue #71).
- [ ] Manual smoke test against Iotas and a real sync round-trip on ocnotes-android, since both are external clients with no CI covering ocnotes' backend.

## Phases

| Phase | Title | Contribution | Why Separate | Detail | Status |
|-------|-------|--------------|--------------|--------|--------|
| 1 | WebDAV-backed store | Replaces the SQLite content store with a WebDAV-backed one, API contract unchanged, fully tested locally | Must be done and tested before touching the 4 real production notes | [Phase](phases/phase-1.md) | completed |
| 2 | Migration + production cutover | Migrates the real data and deploys, with E2E validation against all 3 real clients and a rollback path | Depends on Phase 1's code existing and passing tests; touches real user data, needs its own gate | [Phase](phases/phase-2.md) | pending |

## Risks & Open Questions

| Risk/Question | Impact | Mitigation/Answer |
|---------------|--------|-------------------|
| `oc:favorite` not writable via WebDAV (403, verified) | Favorite can't be a native OpenCloud property | Keep it in the local id/favorite index instead (decided, not open) |
| Listing now walks a WebDAV tree instead of one SQL query | Slower listing as note count grows | Accepted at today's scale (4 notes); not optimized in this plan |
| Iotas is the one client with the least local control (upstream GNOME app) | A subtle wire-contract regression would only show up there | Manual smoke test against Iotas is a hard requirement in Phase 2, not optional |

## Changelog

### 2026-12-20

- Plan created, following issue #75 and the live verification against drive.domatix.cloud (Graph drive id, WebDAV PROPFIND/PROPPATCH behavior, `id` type constraint in backend + Android code).
