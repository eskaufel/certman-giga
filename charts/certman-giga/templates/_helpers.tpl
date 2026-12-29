{{/*
Expand the name of the chart.
*/}}
{{- define "certman-giga.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Webhook serving Secret name.
*/}}
{{- define "certman-giga.tlsSecretName" -}}
{{- default (printf "%s-webhook-tls" (include "certman-giga.fullname" .)) .Values.tls.secretName }}
{{- end }}

{{/*
Create a default fully qualified app name.
*/}}
{{- define "certman-giga.fullname" -}}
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
Cluster resource namespace for ClusterIssuer secrets.
*/}}
{{- define "certman-giga.clusterResourceNamespace" -}}
{{- default .Release.Namespace .Values.certManager.namespace }}
{{- end }}

{{/*
Derive the controller ServiceAccount from the cert-manager chart's default fullname.
*/}}
{{- define "certman-giga.certManagerServiceAccountName" -}}
{{- if .Values.certManager.serviceAccountName -}}
{{- .Values.certManager.serviceAccountName -}}
{{- else -}}
{{- $releaseName := required "certManager.releaseName must be set when certManager.serviceAccountName is empty" .Values.certManager.releaseName -}}
{{- if contains "cert-manager" $releaseName -}}
{{- $releaseName | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-cert-manager" $releaseName | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}
{{- end }}

{{/*
Create chart name and version as used by the chart label.
*/}}
{{- define "certman-giga.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Common labels
*/}}
{{- define "certman-giga.labels" -}}
helm.sh/chart: {{ include "certman-giga.chart" . }}
{{ include "certman-giga.selectorLabels" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{/*
Selector labels
*/}}
{{- define "certman-giga.selectorLabels" -}}
app.kubernetes.io/name: {{ include "certman-giga.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
Create the name of the service account to use
*/}}
{{- define "certman-giga.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "certman-giga.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}
