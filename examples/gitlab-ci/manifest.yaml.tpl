# Rendered by `ans resolve` before `kubectl apply`.
# Use |b64 in Kubernetes Secret data so arbitrary secret values remain valid
# YAML and base64 data; `ans resolve` applies the operation client-side.
apiVersion: v1
kind: Secret
metadata:
  name: ans-demo
type: Opaque
data:
  DB_USER: <ans:payments/prod/database#user|b64>
  DB_PASSWORD: <ans:payments/prod/database#password|b64>
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: ans-demo-meta
data:
  environment: prod
