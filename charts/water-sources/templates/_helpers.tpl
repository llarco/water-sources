{{- define "water-sources.labels" -}}
app.kubernetes.io/name: water-sources
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}
