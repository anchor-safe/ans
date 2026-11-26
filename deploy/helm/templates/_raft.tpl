{{- define "anchor-safe.headless" -}}
{{- printf "%s-headless" (include "anchor-safe.fullname" .) -}}
{{- end -}}

{{- define "anchor-safe.raftPeers" -}}
{{- $fullname := include "anchor-safe.fullname" . -}}
{{- $headless := include "anchor-safe.headless" . -}}
{{- $namespace := .Release.Namespace -}}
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
{{- $items := list -}}
{{- range $i := until (int .Values.raft.replicas) -}}
{{- $items = append $items (printf "http://%s-%d.%s.%s.svc:8080" $fullname $i $headless $namespace) -}}
{{- end -}}
{{- join "," $items -}}
{{- end -}}
