# Fix staticcheck findings in metadata tests

Status: in-progress
Mode: card
Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, internal/api/module-context/context.md
Baseline: worktree:f1cc0539c9ef02ed

## Goal
Restore green CI after 0.9.0 by fixing the staticcheck findings in the new metadata test/helper code without changing runtime behavior.
Out: unrelated code, API contract or dependency changes.

## Acceptance Criteria
- AC-001 Given the repository, When `staticcheck ./...` runs, Then it exits 0 with no findings.
- AC-002 Given the metadata API tests, When `go test ./internal/api/` runs, Then GET status codes are checked explicitly and all tests pass.
- AC-003 Given the repository, When `make verify`, `make ui-check`, `make helm-lint`, and plugin bootstrap run, Then they pass.

## Scope
- In: internal/api/metadata_test.go, internal/api/slugs.go, .specs/active/staticcheck-slugs-metadata
- Out: runtime/API/UI code, release metadata, production repos

## Tasks
- [x] T1.1 Check HTTP status on the three metadata GET assertions so `resp` is used. Touches: internal/api/metadata_test.go
      Proof: test internal/api/metadata_test.go TestEntityMetadataAndSlugViews
- [x] T1.2 Remove the unused `takenStrings` helper. Touches: internal/api/slugs.go
      Proof: code internal/api/slugs.go
- [x] T1.3 Run staticcheck and repository checks; record proof. Touches: .specs/active/staticcheck-slugs-metadata/proof-checks.log
      Proof: manual .specs/active/staticcheck-slugs-metadata/proof-checks.log

## Acceptance Coverage
- AC-001 -> T1.2, T1.3
- AC-002 -> T1.1, T1.3
- AC-003 -> T1.3
