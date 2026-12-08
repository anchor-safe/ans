### 2026-12-08 — Optional Ingress and Gateway API exposure

- Added opt-in `ingress` and `httpRoute` values/templates that publish the chart
  Service; empty HTTPRoute backend name/port default to the chart Service.
- The chart still does not create a Gateway, certificate or DNS record.
Card: ans-helm-networking
