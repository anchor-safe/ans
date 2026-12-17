# GitLab CI and Ansible examples

Status: in-progress
Mode: card
Context: .speckeep/constitution.summary.md, REPOSITORY_MAP.md, examples/cli/README.md, cmd/ans/get.go, internal/resolve/parse.go
Baseline: worktree:9de19c151f931919

## Goal
Add a single-job GitLab CI example that resolves ans references and applies manifests, plus a reusable Ansible lookup plugin and example playbook for fetching secrets into templates.
Out: changes to the backend API, schema, release binaries, or production repos.

## Acceptance Criteria
- AC-001 Given a GitLab CI job with `ANS_BACKEND` and a masked `ANS_TOKEN`, When the job runs, Then it resolves `<ans:...>` placeholders in one job and applies the rendered YAML without storing artifacts or printing values.
- AC-002 Given an Ansible controller with `ANS_BACKEND` and `ANS_TOKEN`/`ANS_TOKEN_FILE`, When a playbook uses `lookup('ans', 'project/env/secret#field')`, Then the lookup calls `/v1/resolve`, returns values fail-closed, and the example playbook/template renders them with `no_log: true`.
- AC-003 Given the examples and plugin, When local syntax/behavior checks run, Then the example files parse, the Ansible lookup works against a mock backend, and the existing repository checks remain green.

## Scope
- In: examples/gitlab-ci, examples/ansible, contrib/ansible, README.md, REPOSITORY_MAP.md, .speckeep/changelog, .specs/active/ci-ansible-examples
- Out: backend API changes, CLI changes, release version bumps, production repo commits.

## Tasks
- [x] T1.1 Add single-job GitLab CI example with masked/protected ans variables, `ans resolve`, and no artifacts; include deploy image note and manifest template. Touches: examples/gitlab-ci/.gitlab-ci.yml, examples/gitlab-ci/manifest.yaml.tpl, examples/gitlab-ci/Dockerfile, examples/gitlab-ci/README.md
      Proof: docs examples/gitlab-ci/README.md
- [x] T2.1 Add pure-Python Ansible lookup plugin using `/v1/resolve` and `ANS_BACKEND`/`ANS_TOKEN`/`ANS_TOKEN_FILE`, with fail-closed errors and optional CA/timeout support. Touches: contrib/ansible/plugins/lookup/ans.py, contrib/ansible/module-context/context.md, contrib/ansible/module-context/changelog/2026-12-17-100000-ci-ansible-examples.md
      Proof: code contrib/ansible/plugins/lookup/ans.py
- [x] T2.2 Add runnable Ansible example (playbook, template, inventory, ansible.cfg, README) using `no_log: true` and removing rendered secret output guidance. Touches: examples/ansible/playbook.yml, examples/ansible/templates/app-config.j2, examples/ansible/inventory.ini, examples/ansible/ansible.cfg, examples/ansible/README.md
      Proof: docs examples/ansible/README.md
- [x] T3.1 Update root README with links and add module/root changelog. Touches: README.md, .speckeep/changelog/2026-12-17-100001-ci-ansible-examples.md, REPOSITORY_MAP.md
      Proof: docs README.md
- [x] T3.2 Validate GitLab CI example YAML/template resolution and run Ansible playbook against a mock backend; record proof log. Touches: .specs/active/ci-ansible-examples/proof-checks.log
      Proof: manual .specs/active/ci-ansible-examples/proof-checks.log

## Acceptance Coverage
- AC-001 -> T1.1, T3.2
- AC-002 -> T2.1, T2.2, T3.2
- AC-003 -> T3.2
