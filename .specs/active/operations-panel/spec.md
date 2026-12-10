# Read-only operations panel

Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, ui/module-context/context.md, internal/api/module-context/context.md

## Scope Snapshot

- In scope: admin-only read-only operations view for Raft assembly, keyset state, readiness, backup and escrow.
- Out of scope: raft membership mutations, pod/Kubernetes health, per-node lag probes, secret editing.

## Goal

An admin can answer "is the cluster assembled and serving, which node leads, are keys healthy, is backup/escrow enabled, and is the current node ready?" from one page without using curl.

## Requirements

- RQ-001 Add `/operations` as an admin-only UI route; scoped users are redirected.
- RQ-002 Show cluster ID, store ID, leader, term, applied index, voter count and member list from `GET /v1/cluster`.
- RQ-003 Show key IDs, primary key ID, maintenance state and last re-encrypt result from `GET /v1/keys/status`.
- RQ-004 Show readiness from `/readyz`, including the failure reason when not ready.
- RQ-005 Show backup and key-escrow enabled/last-run summaries with links to `/backups`.
- RQ-006 The page is read-only: no voter mutations, key rotation, backup run or identity changes.
- RQ-007 Loading, error and refresh states follow existing UI patterns.
- RQ-008 Document the page and add UI coverage for cluster, keys and readiness rendering.

## Non-Goals

- Per-node liveness, Raft lag or last-contact probing.
- Kubernetes pod/node health; that remains a cluster monitoring concern.
- Membership add/remove and leader transfer controls.
- A second audit or backup page.

## Acceptance Criteria

### AC-001 Cluster assembly

- Why: an admin needs to know whether Raft has quorum and a leader.
- **Given** a ready cluster, **When** an admin opens `/operations`, **Then** it shows the leader, voter count, term, applied index and every member.
- **Given** no leader, **Then** the page shows a degraded state rather than an empty success.
- Evidence: `ui/src/pages/Operations.test.ts`.

### AC-002 Key and readiness state

- Why: key/readiness failures are the most common operational causes.
- **Given** `GET /v1/keys/status` and `/readyz`, **When** the page loads, **Then** primary key ID, key IDs, maintenance state, readiness and reason are visible.
- Evidence: UI test and production build.

### AC-003 Read-only access boundary

- Why: observability must not expose mutating controls.
- **Given** a scoped token, **When** it opens `/operations`, **Then** it is redirected; the page exposes no mutation buttons.
- Evidence: route guard and UI test.

## Assumptions

- Existing admin endpoints provide enough data; no backend contract change is required.
- Pod health is intentionally out of scope for this page.
- The page does not poll continuously; manual refresh is enough for phase 1.

## Open Questions

none — read-only v1 was confirmed.
