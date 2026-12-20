---
type: planning
entity: todo
plan: "notes-as-files"
updated: "2026-12-20"
---

# Todo: notes-as-files

> Tracking [notes-as-files](plan.md)

## Active Phase: 2 - Migration + production cutover

### Phase Context

- **Scope**: [Phase 2](phases/phase-2.md)
- **Implementation**: Not authored yet
- **Latest Handover**: None
- **Relevant Docs**: `backend/internal/store/notes.go`, `backend/internal/api/server.go`, `backend/internal/attachments/`, Phase 1 impl plan at `implementation/phase-1-impl.md`

### Pending

- [ ] Author/verify the Phase 2 implementation plan against the Phase 1 code (migration script, deploy, E2E) <!-- added: 2026-12-20 -->
- [ ] Migration script/subcommand: read prod `notes.db`, write equivalent WebDAV files/folders, populate `notes_index` preserving existing ids <!-- added: 2026-12-20 -->
- [ ] Backup `notes.db` + current binary on CT 4125 before cutover <!-- added: 2026-12-20 -->
- [ ] Deploy new binary to CT 4125 <!-- added: 2026-12-20 -->
- [ ] E2E validation: curl-level API, Playwright web extension, manual Iotas smoke test, manual ocnotes-android round-trip <!-- added: 2026-12-20 -->
- [ ] Remove `OCNOTES_OWNER` from the real deployment's env (code-side removal already shipped in Phase 1) <!-- added: 2026-12-20 -->
- [ ] Verify rollback procedure is actually runnable, not just documented <!-- added: 2026-12-20 -->
- [ ] Revise README's "the notes are not files" caveat (added in #73) now that it's false <!-- added: 2026-12-20 -->

### In Progress

(none)

### Completed

- [x] Live verification against drive.domatix.cloud: Graph `/me/drive`, WebDAV PROPFIND (etag/lastmodified/fileid/favorite), PROPPATCH favorite (403) <!-- completed: 2026-12-20 -->
- [x] `id` type constraint confirmed in backend + Android code (`int64`) <!-- completed: 2026-12-20 -->
- [x] Issue #75 opened on gnacho/ocnotes <!-- completed: 2026-12-20 -->
- [x] Plan artifacts created (`plan.md`, `phases/phase-1.md`, `phases/phase-2.md`, `todo.md`) <!-- completed: 2026-12-20 -->
- [x] Phase 1 implementation plan authored and grounded against current code (`implementation/phase-1-impl.md`) <!-- completed: 2026-12-20 -->
- [x] Phase 1 executed: store rewritten onto WebDAV (notes + attachments + `notes_index` + auth reuse), `OCNOTES_OWNER` removed, test suite ported onto `webdavtest`, `go test ./...` green (commit `72bc50a`, branch `feat/webdav-backed-store`) <!-- completed: 2026-12-20 -->

### Blocked

(none)

## Changelog

### 2026-12-20

- Plan created following issue #75, after live verification against drive.domatix.cloud confirmed the WebDAV surface (favorite not writable, `id` must stay int64) and the resulting design (WebDAV content + local id/favorite index, auth reuse, no front-matter).
- Phase 1 implementation plan authored (`author-and-verify-implementation-plan`), reviewed and spot-checked against the real code (confirmed `exclude` is handler-side field filtering, `now` locals only fed the removed `modified` param, `currentUser` was never used by `handleUserInfo`).
- Phase 1 executed via `execute-work-package` (implementer BLUEPRINT -> APPROVE-WP1 -> EXECUTE): full store rewrite onto WebDAV, attachments reworked via `Store.Session`, credential threaded through the API layer, dead `store/context.go` removed (shadowed the stdlib `context` package, zero callers), `go test ./...` green, committed as `72bc50a`. No production deploy yet (that's Phase 2).
