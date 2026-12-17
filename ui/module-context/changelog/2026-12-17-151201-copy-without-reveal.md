### 2026-12-17 — Copy secret values without reveal

- Added masked per-field Copy via `GET .../fields/{field}` and Copy JSON via the whole-secret endpoint; both write only to the clipboard and keep values out of revealed state and the DOM.
- Clipboard and API errors remain value-free and stale/competing copy requests are ignored; clipboard writes still require a secure context.
- Existing backend authorization and `reveal`/`reveal_secret` audit events are unchanged.

Card: copy-without-reveal
