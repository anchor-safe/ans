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

{{- define "anchor-safe.anchorageFullname" -}}
{{- printf "%s-anchorage" (include "anchor-safe.fullname" .) | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "anchor-safe.anchorageSecret" -}}
{{- default (printf "%s-keyset" (include "anchor-safe.anchorageFullname" .)) .Values.anchorage.secretName -}}
{{- end -}}

{{- define "anchor-safe.anchorageTokenSecret" -}}
{{- default (printf "%s-token" (include "anchor-safe.anchorageFullname" .)) .Values.anchorage.tokenSecretName -}}
{{- end -}}

{{- define "anchor-safe.anchorageToken" -}}
{{- $name := include "anchor-safe.anchorageTokenSecret" . -}}
{{- $existing := lookup "v1" "Secret" .Release.Namespace $name -}}
{{- if .Values.anchorage.token -}}
{{- .Values.anchorage.token -}}
{{- else if $existing -}}
{{- index $existing.data "token" | b64dec -}}
{{- else -}}
{{- randAlphaNum 32 -}}
{{- end -}}
{{- end -}}

{{- define "anchor-safe.anchorageURL" -}}
{{- printf "http://%s:%d" (include "anchor-safe.anchorageFullname" .) (int .Values.anchorage.port) -}}
{{- end -}}

{{- define "anchor-safe.anchoragePeers" -}}
{{- $name := include "anchor-safe.anchorageFullname" . -}}
{{- $headless := printf "%s-headless" $name -}}
{{- $items := list -}}
{{- range $i := until (int .Values.anchorage.replicas) -}}
{{- $items = append $items (printf "http://%s-%d.%s.%s.svc:%d" $name $i $headless $.Release.Namespace (int $.Values.anchorage.port)) -}}
{{- end -}}
{{- join "," $items -}}
{{- end -}}

{{- define "anchor-safe.argocdNamespace" -}}
{{- default .Release.Namespace .Values.argocd.namespace -}}
{{- end -}}

{{- define "anchor-safe.pluginTokenSecret" -}}
{{- if .Values.argocd.pluginToken.existingSecret -}}
{{- .Values.argocd.pluginToken.existingSecret -}}
{{- else if .Values.argocd.pluginToken.bootstrap -}}
{{- default (printf "%s-plugin-token" (include "anchor-safe.fullname" .)) .Values.argocd.pluginToken.secretName -}}
{{- else -}}
{{- printf "%s-token" (include "anchor-safe.fullname" .) -}}
{{- end -}}
{{- end -}}

{{- define "anchor-safe.validateArgocd" -}}
{{- if .Values.argocd.enabled -}}
{{- if and .Values.argocd.pluginToken.bootstrap .Values.argocd.pluginToken.existingSecret -}}
{{- fail "argocd.pluginToken.bootstrap and argocd.pluginToken.existingSecret are mutually exclusive" -}}
{{- end -}}
{{- if and (ne (include "anchor-safe.argocdNamespace" .) .Release.Namespace) (not .Values.argocd.pluginToken.bootstrap) (not .Values.argocd.pluginToken.existingSecret) -}}
{{- fail "cross-namespace Argo CD requires argocd.pluginToken.bootstrap=true or argocd.pluginToken.existingSecret" -}}
{{- end -}}
{{- end -}}
{{- end -}}
