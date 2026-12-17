# Ansible example: secrets in templates with a lookup plugin

The example uses the pure-Python lookup plugin at
[`contrib/ansible/plugins/lookup/ans.py`](../../contrib/ansible/plugins/lookup/ans.py).
It calls the same `POST /v1/resolve` API as the CLI and fails the play when a
reference is missing, forbidden or the backend is unreachable.

## Prerequisites

- Ansible on the controller/execution environment.
- A schema-4 Anchor Safe backend reachable over HTTPS (or a local dev backend).
- A scoped viewer token stored in the controller environment, not in the
  playbook:

```bash
export ANS_BACKEND="https://ans.example.com"
export ANS_TOKEN_FILE="$HOME/.ans-gitlab-token"   # chmod 600; or use ANS_TOKEN
# optional for a private CA:
# export ANS_CA_FILE="/etc/ssl/certs/ans-ca.pem"
```

Create a read-only token for Ansible:

```bash
ans token create --name ansible --env payments/dev:viewer
```

The plugin is loaded from this repository by the example
[`ansible.cfg`](ansible.cfg). In your own project, copy
`contrib/ansible/plugins/lookup/ans.py` into a `lookup_plugins/` directory or
install it in your Ansible collection/execution image, and set
`lookup_plugins` (or `ANSIBLE_LOOKUP_PLUGINS`) accordingly.

## Seed example secrets

The values are fake; substitute your own names in `playbook.yml`:

```bash
ans project create payments
ans env create payments dev
ans secret create payments/dev/database
ans set payments/dev/database#user --value app
ans set 'payments/dev/database#password' --value 'p@ss w0rd/42'
```

## Run

```bash
cd examples/ansible
ansible-playbook playbook.yml
```

The playbook resolves two references into task variables, renders
[`templates/app-config.j2`](templates/app-config.j2) to
`/tmp/ans-example/app-config.yaml` with mode `0600`, and sets `no_log: true`
on the task. Check the rendered output and then remove it:

```bash
cat /tmp/ans-example/app-config.yaml   # contains the resolved secret
rm -rf /tmp/ans-example
```

## Use in your own templates

```yaml
vars:
  db_password: "{{ lookup('ans', 'payments/dev/database#password') }}"
  db_password_b64: "{{ db_password | b64encode }}"
  db_password_json: "{{ db_password | to_json }}"
```

```jinja2
DB_PASSWORD={{ db_password }}
TOKEN_SHA256={{ db_password | hash('sha256') }}
```

The lookup returns the raw field value; use standard Ansible/Jinja filters for
encoding and transformation. For reference operations supported by
`ans resolve` (`b64`, `jsonPath`, `split`, ...), use the CLI in a pipeline or
transform the returned value with Jinja filters.

Lookup options (environment variables are recommended):

| Option / env | Purpose |
|---|---|
| `ANS_BACKEND` / `backend` | Backend base URL, e.g. `https://ans.example.com` |
| `ANS_TOKEN_FILE` / `token_file` | File containing the token (preferred) |
| `ANS_TOKEN` | Token value in the controller environment |
| `ANS_CA_FILE` / `ca_file` | Optional custom CA PEM for backend TLS |
| `ANS_HTTP_TIMEOUT` / `timeout` | Request timeout in seconds, default `30` |

## Record where the secret is used

The lookup returns values without registering usage. To make the secret's **Used by** panel show the playbook/inventory and owner, register the usage from the controller or a CI step with a token that has `--can-register-apps` and view access:

```bash
ans usage register --kind ansible --name db-prod --namespace prod \
  --repo infra/ansible --path playbooks/db.yml --revision main \
  --owner dba-team payments/dev/database#user payments/dev/database#password
```

Pass the same `--kind`, `--name`, `--namespace`, `--repo` and `--path` with `--clear` when the playbook no longer references the secret. `ans check < playbook-template.yml` validates references without revealing values; the lookup plugin itself remains read-only.

## Safety notes

- Keep `no_log: true` on tasks that consume secret values and never add
  `debug: var=...` for them.
- Rendered files contain plaintext secrets: use mode `0600`, a private
  temporary directory and remove them when the play finishes.
- Do not put `ANS_TOKEN` into playbook YAML or commit it; use a secret manager,
  CI masked variable or `ANS_TOKEN_FILE`.
- The plugin is fail-closed and does not print values or tokens in errors.
