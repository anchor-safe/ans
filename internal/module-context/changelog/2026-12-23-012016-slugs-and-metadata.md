### 2026-12-23 — Entity metadata and slug fallback

- Added optional display name, description, owner, tags, actor and timestamp metadata to `Index`, `EnvMeta` and `SecretMeta` inside the encrypted index; schema stays 4 and old records fall back to slug.
- Added bounded validation/normalization for display names, descriptions, owners and tags.

Card: slugs-and-metadata
