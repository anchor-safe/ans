{{- define "anchor-safe.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "anchor-safe.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name (include "anchor-safe.name" .) | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}

{{- define "anchor-safe.labels" -}}
app.kubernetes.io/name: {{ include "anchor-safe.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version }}
{{- end -}}

{{- define "anchor-safe.selectorLabels" -}}
app.kubernetes.io/name: {{ include "anchor-safe.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "anchor-safe.basePath" -}}
{{- $base := .Values.basePath | default "" | trimSuffix "/" | trimSuffix "/" -}}
{{- if and $base (not (hasPrefix "/" $base)) -}}
{{- fail "basePath must start with /" -}}
{{- end -}}
{{- $base -}}
{{- end -}}

{{- define "anchor-safe.token" -}}
{{- $name := printf "%s-token" (include "anchor-safe.fullname" .) -}}
{{- $existing := lookup "v1" "Secret" .Release.Namespace $name -}}
{{- if .Values.token -}}
{{- .Values.token -}}
{{- else if $existing -}}
{{- index $existing.data "token" | b64dec -}}
{{- else -}}
{{- randAlphaNum 32 -}}
{{- end -}}
{{- end -}}
