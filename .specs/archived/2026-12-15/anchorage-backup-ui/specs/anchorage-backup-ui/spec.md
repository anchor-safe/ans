# Anchorage Envelope Backup Visibility

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/anchorage/module-context/context.md, internal/api/module-context/context.md, ui/module-context/context.md, cmd/module-context/context.md, deploy/helm/module-context/context.md

## Scope Snapshot

- In scope: expose Anchorage envelope backup status and object listing through the admin API and show them on the Backups page; prepare release 0.7.3 version/reference updates including production values/README.
- Out of scope: adding a remote "Escrow now" or "Run Anchorage backup" action, changing backup schedules or encryption, or touching the production cluster.

## Context

- Anchorage already uploads the passphrase-encrypted envelope to its separate bucket and reports `backup.last_at`/`last_error` on its own status API; only the ans Backups UI lacked a view.
- `ans-backend` already has the Anchorage URL/token/CA when `key-source=anchorage`; it can proxy the admin-only status and object metadata without reading objects or secrets.
- Existing data backup, key escrow and cast-off behavior must stay unchanged; production repo edits are not applied or committed here.

## Goal

Admins can see the Anchorage keyset envelope backup state and recent S3 objects in the ans UI, so the separate `ans-anchorage` backup is visible alongside data snapshots and key escrow. The 0.7.3 release references are prepared for the human to tag and deploy.

## Primary User Flow

1. Admin opens the ans UI Backups page (`/backups`).
2. The page requests data backup, Anchorage status, and—when configured—the Anchorage envelope object list.
3. The page shows Anchorage state, last upload/error, and recent `latest.json`/timestamped envelope objects.
4. If Anchorage or its backup is not configured, the page says so; if Anchorage is unavailable or the list fails, only that panel shows an error and data backups/escrow still render.

## Requirements

- RQ-001 Anchorage service lists backup objects in `<prefix>` and reports backup status through an authenticated admin-only backend API (`/v1/anchorage/status`, `/v1/anchorage/backups`).
- RQ-002 Backend proxies Anchorage status/list using its configured `--anchorage-url`/token and maps backup-disabled/unavailable states safely; no keyset/token/S3 credentials are exposed.
- RQ-003 Backups page shows Anchorage envelope backup status and recent envelope objects, with disabled/error states that do not break existing panels.
- RQ-004 Compose drill verifies the new admin API against real MinIO-backed Anchorage; docs and module contexts describe the contract.
- RQ-005 All 0.7.2 version/release references are bumped to 0.7.3 across chart, images, tests/docs and production values/README.

## Acceptance Criteria

### AC-001 Admin sees Anchorage envelope backups in the UI

- Why this matters: the separate keyset envelope backup is visible without S3 console access.
- **Given** Anchorage with `anchorage.backup.enabled=true` and objects in `ans-anchorage`
- **When** an admin opens `/backups`
- **Then** the page shows Anchorage backup status (last upload/error) and recent envelope objects; non-admins remain forbidden from the APIs.
- Evidence: UI tests, API tests, compose smoke output.

### AC-002 Disabled/unavailable Anchorage does not break the page

- Why this matters: backups and escrow remain usable when Anchorage is absent/unreachable.
- **Given** Anchorage integration or envelope backup is not configured
- **When** the page loads
- **Then** the Anchorage panel shows disabled/not configured; if the request fails, only the panel shows an error while data backup/escrow stay rendered.
- Evidence: API tests + Backups component tests.

### AC-003 Release 0.7.3 is ready for the human

- Why this matters: images/chart/tests/production values must agree before tagging.
- **Given** the implementation is finished
- **When** version references are checked
- **Then** chart version, appVersion, `ANS_VERSION`, image tags, docs/tests defaults and production values/README use `0.7.3`, and local checks pass.
- Evidence: `make ui-check`, Go/Helm checks, grep check, release prep files.

## Assumptions

- `ans-anchorage` remains a separate bucket managed by Anchorage; the backend only proxies through the existing Anchorage token.
- Existing 0.7.2 behavior (Anchorage status fields, backup schedule, restore flow) remains unchanged.

## Open Questions

- none
