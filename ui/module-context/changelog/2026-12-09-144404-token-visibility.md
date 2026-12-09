### 2026-12-09 — Make the one-time token visible

- A create or rotate response now opens a non-dismissible token dialog with
  Copy and "I stored it"; backdrop, Escape and the header X cannot close it.
- The identity key action is labelled "New token" and explains that the old
  token stops working; the page states that tokens are hash-only and cannot be
  re-shown.
- Added TokenDialog tests for rendering and acknowledgement.
- Project and secret binding inputs now suggest existing names; secrets load for the selected project and free text still works.
- Admin pages stay mounted while `/v1/me` refreshes, so `invalidate()` no longer drops the token dialog before it renders.

Card: token-visibility
