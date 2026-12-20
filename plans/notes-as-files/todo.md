---
type: planning
entity: todo
plan: "notes-as-files"
updated: "2026-12-20"
---

# Todo: notes-as-files

> Tracking [notes-as-files](plan.md)

## Active Phase: 1 - WebDAV-backed store

### Phase Context

- **Scope**: [Phase 1](phases/phase-1.md)
- **Implementation**: Not authored yet
- **Latest Handover**: None
- **Relevant Docs**: `backend/internal/store/notes.go`, `backend/internal/api/server.go`, `backend/internal/attachments/`

### Pending

- [ ] Author/verify the Phase 1 implementation plan against current `backend/internal/store` code <!-- added: 2026-12-20 -->
- [ ] WebDAV client wrapper for the backend <!-- added: 2026-12-20 -->
- [ ] Note CRUD mapped to real files (category=folder, title=filename, pure markdown content) <!-- added: 2026-12-20 -->
- [ ] Local id/favorite index (no note content) <!-- added: 2026-12-20 -->
- [ ] Attachments moved to the same WebDAV space <!-- added: 2026-12-20 -->
- [ ] Port/adapt the existing Go test suite to the new store <!-- added: 2026-12-20 -->
- [ ] Remove `OCNOTES_OWNER` / `user` column scoping <!-- added: 2026-12-20 -->

### In Progress

(none)

### Completed

- [x] Live verification against drive.domatix.cloud: Graph `/me/drive`, WebDAV PROPFIND (etag/lastmodified/fileid/favorite), PROPPATCH favorite (403) <!-- completed: 2026-12-20 -->
- [x] `id` type constraint confirmed in backend + Android code (`int64`) <!-- completed: 2026-12-20 -->
- [x] Issue #75 opened on gnacho/ocnotes <!-- completed: 2026-12-20 -->
- [x] Plan artifacts created (`plan.md`, `phases/phase-1.md`, `phases/phase-2.md`, this file) <!-- completed: 2026-12-20 -->

### Blocked

(none)

## Changelog

### 2026-12-20

- Plan created following issue #75, after live verification against drive.domatix.cloud confirmed the WebDAV surface (favorite not writable, `id` must stay int64) and the resulting design (WebDAV content + local id/favorite index, auth reuse, no front-matter).
