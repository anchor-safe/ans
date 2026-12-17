# SPDX-License-Identifier: Apache-2.0
"""Ansible lookup plugin for Anchor Safe (ans).

Resolves one or more ``project/env/secret#field`` references through the
Anchor Safe backend's batch ``POST /v1/resolve`` endpoint and fails closed on
missing references, denied access, invalid references or backend errors.

Configuration comes from the controller environment (recommended) or lookup
keyword arguments:

- ``ANS_BACKEND`` / ``backend`` (default ``http://127.0.0.1:8080``)
- ``ANS_TOKEN_FILE`` / ``token_file`` or ``ANS_TOKEN`` (never log the token)
- ``ANS_CA_FILE`` / ``ca_file`` for a custom CA bundle
- ``timeout`` (seconds, default 30) or ``ANS_HTTP_TIMEOUT``

Values are returned to Ansible and are never printed by this plugin. Use
``no_log: true`` on tasks that consume the values and never render secrets
into world-readable files or logs.
"""

from __future__ import annotations

import json
import os
import re
import ssl
import urllib.error
import urllib.request

from ansible.errors import AnsibleError
from ansible.plugins.lookup import LookupBase

DOCUMENTATION = r"""
name: ans
short_description: Resolve Anchor Safe secret references
description:
  - Fetches one or more secret fields from an Anchor Safe backend using the
    all-or-nothing batch endpoint C(POST /v1/resolve).
  - Fails closed when a reference is invalid, missing, forbidden, or the
    backend cannot be reached.
  - Requires a viewer token configured through C(ANS_TOKEN) or
    C(ANS_TOKEN_FILE); the token is never included in errors.
options:
  _terms:
    description:
      - References in C(project/env/secret#field) form. An enclosing
        C(<ans:...>) wrapper is accepted without an operation suffix.
    required: true
    type: list
    elements: str
  backend:
    description: Anchor Safe backend base URL.
    env:
      - name: ANS_BACKEND
    default: http://127.0.0.1:8080
    type: str
  token_file:
    description: File containing the bearer token (overrides ANS_TOKEN).
    env:
      - name: ANS_TOKEN_FILE
    type: str
  ca_file:
    description: Optional PEM CA bundle for the backend TLS endpoint.
    env:
      - name: ANS_CA_FILE
    type: str
  timeout:
    description: HTTP request timeout in seconds.
    default: 30
    type: float
"""

EXAMPLES = r"""
- name: Render a secret into a file owned by root
  ansible.builtin.template:
    src: config.j2
    dest: /etc/myapp/config.yaml
    mode: "0600"
  vars:
    db_password: "{{ lookup('ans', 'payments/prod/database#password') }}"
  no_log: true
"""

RETURN = r"""
_ans:
  description: One resolved string value per requested reference, in order.
  returned: always
  type: list
  elements: str
"""

_PROJECT_RE = re.compile(r"^[a-z0-9][a-z0-9.-]{0,62}$")
_ENV_RE = re.compile(r"^[a-z0-9][a-z0-9.-]{0,62}$")
_SECRET_RE = re.compile(r"^[a-z0-9][a-z0-9._-]{0,127}$")
_FIELD_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$")
MAX_ERROR_BODY = 64 * 1024


def _parse_reference(term):
    if not isinstance(term, str):
        raise AnsibleError("ans lookup: references must be strings in project/env/secret#field form")
    value = term.strip()
    if value.startswith("<ans:") and value.endswith(">"):
        value = value[5:-1]
    if "|" in value:
        raise AnsibleError(
            "ans lookup: operations are not supported; return the value and use Jinja filters "
            "or ans resolve"
        )
    scope, sep, field = value.partition("#")
    if not sep or not field:
        raise AnsibleError(
            f"ans lookup: invalid reference {term!r}; expected project/env/secret#field"
        )
    parts = scope.split("/")
    if len(parts) != 3:
        raise AnsibleError(
            f"ans lookup: invalid reference {term!r}; expected project/env/secret#field"
        )
    project, env, secret = parts
    if (
        not _PROJECT_RE.match(project)
        or not _ENV_RE.match(env)
        or not _SECRET_RE.match(secret)
        or not _FIELD_RE.match(field)
    ):
        raise AnsibleError(
            f"ans lookup: invalid reference {term!r}; expected project/env/secret#field"
        )
    return {
        "project": project,
        "env": env,
        "secret": secret,
        "field": field,
        "key": f"{project}/{env}/{secret}#{field}",
    }


def _read_token(kwargs):
    token_file = kwargs.get("token_file") or os.environ.get("ANS_TOKEN_FILE")
    if token_file:
        try:
            with open(token_file, "r", encoding="utf-8") as handle:
                token = handle.read().strip()
        except OSError as exc:
            raise AnsibleError(f"ans lookup: cannot read token file: {exc}") from exc
    else:
        token = os.environ.get("ANS_TOKEN", "").strip()
    if not token:
        raise AnsibleError(
            "ans lookup: a token is required via ANS_TOKEN or ANS_TOKEN_FILE"
        )
    return token


def _request_timeout(kwargs):
    raw = kwargs.get("timeout")
    if raw is None:
        raw = os.environ.get("ANS_HTTP_TIMEOUT", "30")
    try:
        timeout = float(raw)
    except (TypeError, ValueError) as exc:
        raise AnsibleError("ans lookup: timeout must be a positive number") from exc
    if timeout <= 0:
        raise AnsibleError("ans lookup: timeout must be a positive number")
    return timeout


def _ssl_context(kwargs):
    ca_file = kwargs.get("ca_file") or os.environ.get("ANS_CA_FILE")
    if not ca_file:
        return None
    try:
        return ssl.create_default_context(cafile=ca_file)
    except (OSError, ValueError) as exc:
        raise AnsibleError(f"ans lookup: cannot load CA file: {exc}") from exc


def _error_from_response(status, raw):
    code = "http_error"
    message = f"HTTP {status}"
    details = {}
    try:
        payload = json.loads(raw.decode("utf-8", errors="replace"))
        error = payload.get("error") if isinstance(payload, dict) else None
        if isinstance(error, dict):
            code = error.get("code") or code
            message = error.get("message") or message
            details = error.get("details") or {}
    except (ValueError, AttributeError):
        pass
    if isinstance(details, dict):
        missing = details.get("missing")
        forbidden = details.get("forbidden")
        if isinstance(missing, list) and missing:
            message += f" (missing: {', '.join(str(item) for item in missing)})"
        if isinstance(forbidden, list) and forbidden:
            message += f" (forbidden: {', '.join(str(item) for item in forbidden)})"
    if status == 401:
        message = "backend rejected the token"
    return f"ans lookup: HTTP {status} {code}: {message}"


def _resolve_references(refs, kwargs):
    backend = (
        kwargs.get("backend")
        or os.environ.get("ANS_BACKEND")
        or "http://127.0.0.1:8080"
    ).strip().rstrip("/")
    if not backend:
        raise AnsibleError("ans lookup: backend URL is empty")
    token = _read_token(kwargs)
    context = _ssl_context(kwargs)
    timeout = _request_timeout(kwargs)

    body = json.dumps(
        {
            "refs": [
                {
                    "project": ref["project"],
                    "env": ref["env"],
                    "secret": ref["secret"],
                    "field": ref["field"],
                }
                for ref in refs
            ]
        }
    ).encode("utf-8")
    request = urllib.request.Request(
        backend + "/v1/resolve",
        data=body,
        method="POST",
        headers={
            "Authorization": "Bearer " + token,
            "Accept": "application/json",
            "Content-Type": "application/json",
        },
    )
    try:
        if context is None:
            response = urllib.request.urlopen(request, timeout=timeout)
        else:
            response = urllib.request.urlopen(request, timeout=timeout, context=context)
        with response:
            raw = response.read()
    except urllib.error.HTTPError as exc:
        try:
            raw = exc.read(MAX_ERROR_BODY)
        except OSError:
            raw = b""
        raise AnsibleError(_error_from_response(exc.code, raw)) from exc
    except (urllib.error.URLError, TimeoutError, OSError) as exc:
        reason = getattr(exc, "reason", exc)
        raise AnsibleError(f"ans lookup: backend request failed: {reason}") from exc

    try:
        payload = json.loads(raw.decode("utf-8"))
        values = payload.get("values")
        if not isinstance(values, dict):
            raise ValueError("values is not an object")
    except (UnicodeDecodeError, ValueError) as exc:
        raise AnsibleError("ans lookup: backend returned an invalid response") from exc

    result = []
    for ref in refs:
        value = values.get(ref["key"])
        if not isinstance(value, str):
            raise AnsibleError(
                f"ans lookup: backend response did not include {ref['key']}"
            )
        result.append(value)
    return result


class LookupModule(LookupBase):
    def run(self, terms, variables=None, **kwargs):
        if not terms:
            return []
        refs = [_parse_reference(term) for term in terms]
        return _resolve_references(refs, kwargs)
