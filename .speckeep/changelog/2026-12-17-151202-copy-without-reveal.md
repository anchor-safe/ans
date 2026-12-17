### 2026-12-17 — Copy secret values without reveal

- Added masked per-field Copy and Copy JSON in the secret detail UI; values go directly to the clipboard without being revealed or added to the DOM.
- Added API coverage/tests for single-field reads, value-free failures, clipboard errors and stale/competing copy requests.
- Documented that copy still uses existing backend authorization and audit events (`reveal` / `reveal_secret`); no backend API change.

Card: copy-without-reveal
