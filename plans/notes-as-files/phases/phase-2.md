---
type: planning
entity: phase
plan: "notes-as-files"
phase: 2
status: pending
created: "2026-12-20"
updated: "2026-12-20"
---

# Phase 2: Migration + production cutover

> Part of [notes-as-files](../plan.md)

## Objective

Migrate the real production data (4 notes in `notes.db` on CT 4125) into real WebDAV files, deploy the Phase 1 backend, and verify end-to-end against the three real clients (web extension, Iotas, ocnotes-android), with a verified rollback path.

## Scope

### Includes

- A migration script/subcommand that reads the production `notes.db`, creates the equivalent WebDAV files/folders (category, title, content) and populates the local id/favorite index, preserving the existing `id` values so clients with cached state don't see IDs change under them.
- Backup of `notes.db` and the current binary before cutover (same pattern as the multiuser migration in issue #24).
- Deploy of the new binary to CT 4125, same systemd unit, same port.
- E2E validation: curl-level checks against the real API (CRUD, attachments, `If-Match`, `pruneBefore`), Playwright E2E for the web extension, manual smoke test against Iotas, manual round-trip sync test on ocnotes-android.
- Removal of `OCNOTES_OWNER` from `/etc/ocnotes/env` (or `opencloud-apps` env, wherever ocnotes runs today) once the new auth model is confirmed working.
- Rollback procedure documented and verified runnable (old binary + `notes.db` backup) before declaring the cutover done.

### Excludes

- Any further design change to the store (that's Phase 1's job, already merged by the time this phase starts).
- Scaling/perf work for listing (out of scope for the whole plan, see plan.md).

## Prerequisites

- [ ] Phase 1 merged: WebDAV-backed store passing its own test suite.

## Deliverables

- [ ] Migration script/subcommand, run once against prod data (dry-run diffed first).
- [ ] 4 real notes present as real `.md` files in `Notes/` on drive.domatix.cloud, verified title/content/category/favorite match the pre-migration data.
- [ ] New binary deployed and running on CT 4125.
- [ ] E2E validation results (curl, Playwright, manual Iotas/Android) attached to the PR or issue.
- [ ] Documented, verified rollback steps.
- [ ] README's "the notes are not files" caveat (added in #73, closing #72) revised now that it's false.

## Acceptance Criteria

- [ ] Each of the 4 migrated notes matches its pre-migration title/content/category/favorite exactly (diffed, not assumed).
- [ ] The web extension works against the new backend with 0 JS errors (same bar as previous ocnotes deploys).
- [ ] Iotas can read and sync against the new backend without any client-side change.
- [ ] ocnotes-android can read and sync against the new backend without any client-side change.
- [ ] `systemctl status ocnotes`/`opencloud-apps` (whichever serves notes at cutover time) shows 0 restarts after deploy.
- [ ] Rollback has been dry-run or otherwise verified executable, not just written down.

## Dependencies on Other Phases

| Phase | Relationship | Notes |
|-------|-------------|-------|
| 1 | blocked-by | Needs the WebDAV-backed store merged and tested first |

## Notes

- This phase touches real user data (the user's own 4 notes); the migration must be diffed and reversible before it's considered done, per the house's verification gate (no "should have worked").
