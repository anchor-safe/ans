# Anchor Safe: Encrypted Local Secret Core

## Scope Snapshot

- In scope: a single-process backend and CLI that can create, read, overwrite and delete encrypted secret fields in a local store, plus a batch resolve API and audit events.
- Out of scope: replication, Helm packaging, Argo CD plugin, placeholder grammar, web UI, backups, authorization beyond a shared token.

## Goal

A platform engineer can run Anchor Safe locally, store a secret, read it back, and prove that the on-disk artifact, logs and audit stream never contain the plaintext. This establishes the crypto and data path that every later feature builds on, without requiring a cluster.

## Primary User Flow

1. Starting point: an operator has the repository cloned and Docker available.
2. Main interaction: they start the backend, set a field with the CLI, read it back, and inspect the data directory and logs.
3. Outcome: values round-trip exactly; stored bytes are ciphertext; audit events describe the operation without exposing the value.
4. Failure path: a missing or wrong key, an unknown field, or an invalid name produces an explicit typed error and no partial output.

## User Stories

- P1 Story: as the operator, I create a secret and read it back so that I trust the store before anything else depends on it.
- P1 Story: as the operator, I inspect the data file and logs and find no plaintext, so that I can defend keeping ciphertext in Git and backups.
- P2 Story: as the operator, I rotate or lose a key and get a clear failure instead of silently wrong data.

## MVP Slice

Delivers `AC-001`, `AC-002`, `AC-003`, `AC-006` first: create, read, prove ciphertext at rest, fail closed on a wrong key.

## First Deployable Outcome

`docker compose up` starts the backend; `ans set` and `ans get` work from the host; the data directory and stdout can be inspected for leakage. No cluster, Helm chart or Argo CD involvement yet.

## Scope

- Project-scoped containers of named fields, each stored as one encrypted document per project.
- Envelope encryption with a key generated on first start and reused on restart.
- A shared bearer token authenticating every API call except health endpoints.
- CLI commands for set, get, delete, list projects and list fields.
- Batch resolve endpoint that returns values for several field references in one call.
- JSON audit events on stdout for every read and write.
- Structured configuration resolved from flags, environment, config file and defaults.

## Context

- The constitution fixes the crypto library, storage engine, routing, configuration and CLI frameworks; this spec deliberately does not restate them.
- Replication arrives in a later feature: the HTTP contract and data model in this slice must not assume that storage is local or that only one writer exists.
- A later Argo CD feature consumes the resolve endpoint; the endpoint must therefore be usable without knowing the placeholder syntax.
- The store is the only persistence: no database server, no external service.

## Dependencies

- Go toolchain and Docker for the local development profile.
- A writable data directory and a writable key location, both configurable.
- No cross-spec dependencies.

## Requirements

- RQ-001 The backend stores secrets grouped by project and identified by a field name.
- RQ-002 Values are encrypted before persistence; only ciphertext reaches the data directory.
- RQ-003 A key is generated automatically on first start, persisted with restrictive permissions, and reused on restart.
- RQ-004 A missing, unreadable or mismatched key fails reads explicitly and marks the instance not ready.
- RQ-005 Every project document is bound to its project identity, store identity and revision, so a copied blob fails to decrypt elsewhere.
- RQ-006 Overwriting a field replaces the value and increases the project revision; reading returns only the current value.
- RQ-007 Deleting a field removes it; subsequent reads fail with a not-found error.
- RQ-008 The resolve endpoint accepts several project/field references and returns either all requested values or a single error that lists every missing reference; it never returns a partial success.
- RQ-009 Every API call except liveness and readiness requires a valid bearer token.
- RQ-010 Every read and write emits one JSON audit event containing caller, project, field names and decision, and never the value.
- RQ-011 Invalid project or field names and empty values are rejected before any write.
- RQ-012 Configuration precedence is flags over environment over config file over defaults, and the effective non-secret configuration is reported at startup.
- RQ-013 The process refuses to start if the data directory is already locked by another process, rather than risking corruption.

## Non-Goals

- Raft replication, quorum, leader forwarding, snapshots and fault tolerance.
- Kubernetes manifests, Helm chart, headless services and Argo CD integration.
- Placeholder syntax and render-time substitution.
- Web UI.
- Value history, revisions exposed to callers, pinning or restore of previous values.
- Per-project authorization, multi-tenancy, OIDC or user identities.
- KMS, HSM or external key management.
- Automated backup and restore procedures.
- Dynamic secrets, PKI, leases or TTLs.

## Acceptance Criteria

### AC-001 Create and read a field

- Why this matters: the product is worthless if a stored value cannot be read back exactly.
- **Given** a running backend with an initialized store and a valid token
- **When** the operator sets `payments/db-password` to a value and then reads it
- **Then** the read prints exactly the stored value and exits successfully
- Evidence: terminal transcript of set and get, and the store file size increasing.

### AC-002 No plaintext at rest or in logs

- Why this matters: ciphertext at rest is the core promise of the product.
- **Given** a field holding a unique random marker value
- **When** the operator searches the data directory, the captured backend stdout and the audit stream for that marker
- **Then** the marker appears in none of them
- Evidence: empty search output, and audit events that mention the field name and a digest but not the value.

### AC-003 Wrong or missing key fails closed

- Why this matters: silently returning garbage or empty values would corrupt deployments.
- **Given** a store written with key A
- **When** the backend starts with key B, or with no key available
- **Then** reads fail with an explicit error code, readiness is false, and no value or partial value is returned
- Evidence: error response body, readiness endpoint output, and process logs without secret material.

### AC-004 Overwrite replaces the value

- Why this matters: operators must be able to rotate a secret in place.
- **Given** an existing field
- **When** the operator sets the same field to a new value
- **Then** a new read returns only the new value and the project revision is greater than before
- Evidence: two reads showing old and new values and the revision reported by the API.

### AC-005 Delete removes the field

- Why this matters: stale credentials must be removable.
- **Given** an existing field
- **When** the operator deletes it and then reads it
- **Then** the delete succeeds and the read fails with a not-found error
- Evidence: status of both calls and the field absent from the listing.

### AC-006 Batch resolve is all-or-nothing

- Why this matters: a renderer must never deploy a secret with a silently missing value.
- **Given** project `payments` with fields `a` and `b`, and no field `missing`
- **When** a caller resolves `payments/a`, `payments/b` and `payments/missing` in one request
- **Then** the response contains no values at all and names every missing reference
- Evidence: response status and body; a second request without the missing reference returns both values.

### AC-007 Blob rebinding is rejected

- Why this matters: a copied ciphertext must not become readable under another name.
- **Given** a valid ciphertext blob stored for project A
- **When** the blob is copied byte-for-byte into project B's record and read
- **Then** decryption fails and no value is returned
- Evidence: an automated test asserting the failure and unchanged store state.

### AC-008 Key bootstrap survives restart

- Why this matters: "install and it just works" depends on automatic key creation.
- **Given** an empty data directory and no key file
- **When** the backend starts for the first time and later restarts
- **Then** the first start creates the key with owner-only permissions, and after restart the previously stored value is still readable
- Evidence: key file path and mode, first and second read outputs.

### AC-009 Authentication is enforced

- Why this matters: the store must not be readable by default on a shared network.
- **Given** a running backend
- **When** a request to any value-bearing endpoint is sent without a token or with a wrong token
- **Then** the response is unauthorized, contains no data, and health endpoints still answer
- Evidence: status codes for each case.

### AC-010 Audit events are complete and value-free

- Why this matters: operators need an access trail without adding a second leak surface.
- **Given** a successful set, get and delete
- **When** the captured stdout is parsed line by line
- **Then** each operation produced exactly one valid JSON event with caller, project, field names and decision, and none contains the value
- Evidence: parsed events and a search for the value returning nothing.

### AC-011 Input validation rejects bad names and empty values

- Why this matters: garbage identifiers make the store unrecoverable later.
- **Given** a project or field name containing unsupported characters, or an empty value
- **When** it is submitted
- **Then** the request is rejected with a machine-readable error code and the store is unchanged
- Evidence: status codes and unchanged revision.

### AC-012 Arbitrary text round-trips

- Why this matters: passwords and keys contain newlines, quotes and non-ASCII characters.
- **Given** a value containing newlines, quotes, a pipe character and non-ASCII text
- **When** it is stored and read back
- **Then** the returned bytes are identical to the input
- Evidence: byte-level comparison in a test.

### AC-013 A second process cannot open the store

- Why this matters: two writers on one file corrupt data.
- **Given** a backend already running on a data directory
- **When** a second process starts against the same directory
- **Then** the second process exits with a clear error and the first continues serving
- Evidence: exit code and message of the second process, and a successful read from the first.

## Assumptions

- Single-tenant usage: one shared bearer token is enough for this slice.
- Values are UTF-8 strings; a single value is limited to 64 KiB and a project document to 1 MiB.
- Project and field names are case-sensitive and restricted to lowercase letters, digits, dots and hyphens for projects and to letters, digits, dots, underscores and hyphens for fields.
- The data directory and key location are provided by the operator; no defaults point outside the configured paths.
- `ans get` writes the value to stdout and nothing else, so it can be used in scripts.
- Audit output goes to stdout only; no file sink in this slice.
- The local development profile uses one backend instance; the one-writer rule is enforced, not assumed.

## Success Criteria

- SC-001 From `docker compose up` to a successful `ans get`, following the README, takes under five minutes on a clean machine.
- SC-002 A search for the marker value across the data directory, logs and audit stream returns zero matches in the automated leakage test.
- SC-003 Create-then-read latency stays under 100 ms locally for a project with 100 fields.

## Edge Cases

- Empty project: listing fields returns an empty list, and reading any field returns not-found.
- Empty value: rejected rather than stored, so absence and empty string do not become indistinguishable.
- Oversized value or document: rejected with a size error, store unchanged.
- Corrupted or truncated store file: the backend fails to start or fails the read with an explicit error; it never returns partial data.
- Key file readable by group or others: startup refuses to use it and reports the required permissions.
- Concurrent writes to the same field from two callers: the later write wins and the revision increases; no torn document is observable.
- Unicode field names or names with uppercase letters: rejected by validation.

## Open Questions

- none
