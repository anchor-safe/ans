{{- define "anchor-safe.headless" -}}
{{- printf "%s-headless" (include "anchor-safe.fullname" .) -}}
{{- end -}}

{{- define "anchor-safe.raftPeers" -}}
{{- $fullname := include "anchor-safe.fullname" . -}}
{{- $headless := include "anchor-safe.headless" . -}}
{{- $namespace := .Release.Namespace -}}
{{- $basePath := include "anchor-safe.basePath" . -}}
{{- $port := int .Values.raft.port -}}
{{- $items := list -}}
{{- range $i := until (int .Values.raft.replicas) -}}
{{- $items = append $items (printf "%s-%d@%s-%d.%s.%s.svc:%d" $fullname $i $fullname $i $headless $namespace $port) -}}
{{- end -}}
{{- join "," $items -}}
{{- end -}}

{{- define "anchor-safe.raftProbeURLs" -}}
{{- $fullname := include "anchor-safe.fullname" . -}}
{{- $headless := include "anchor-safe.headless" . -}}
{{- $namespace := .Release.Namespace -}}
{{- $basePath := include "anchor-safe.basePath" . -}}
{{- $items := list -}}
{{- range $i := until (int .Values.raft.replicas) -}}
{{- $items = append $items (printf "http://%s-%d.%s.%s.svc:8080%s" $fullname $i $headless $namespace $basePath) -}}
{{- end -}}
{{- join "," $items -}}
{{- end -}}
