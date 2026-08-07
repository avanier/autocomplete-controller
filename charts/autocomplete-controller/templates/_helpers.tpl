{{/*
Expand the name of the chart.
*/}}
{{- define "autocomplete-controller.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully qualified app name.
We truncate at 63 chars because some Kubernetes name fields are limited to this (by the DNS naming spec).
If release name contains chart name it will be used as a full name.
*/}}
{{- define "autocomplete-controller.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Create chart name and version as used by the chart label.
*/}}
{{- define "autocomplete-controller.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Common labels
*/}}
{{- define "autocomplete-controller.labels" -}}
helm.sh/chart: {{ include "autocomplete-controller.chart" . }}
{{ include "autocomplete-controller.selectorLabels" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{/*
Selector labels
*/}}
{{- define "autocomplete-controller.selectorLabels" -}}
app.kubernetes.io/name: {{ include "autocomplete-controller.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
Create the name of the service account to use
*/}}
{{- define "autocomplete-controller.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "autocomplete-controller.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{/*
Public base URL for OpenSearch document templates.
*/}}
{{- define "autocomplete-controller.publicBaseURL" -}}
{{- if .Values.config.publicBaseURL -}}
{{- .Values.config.publicBaseURL | trimSuffix "/" -}}
{{- else -}}
{{- printf "http://%s.%s.svc:%v" (include "autocomplete-controller.fullname" .) .Release.Namespace .Values.service.port -}}
{{- end -}}
{{- end }}

{{/*
Container listen port parsed from config.listenAddress (e.g. ":8080" or "0.0.0.0:8080").
*/}}
{{- define "autocomplete-controller.containerPort" -}}
{{- $addr := .Values.config.listenAddress | default ":8080" -}}
{{- if contains ":" $addr -}}
{{- $addr | splitList ":" | last -}}
{{- else -}}
{{- $addr -}}
{{- end -}}
{{- end }}
