{{- define "eventstorm.labels" -}}
app.kubernetes.io/name: {{ . }}
app.kubernetes.io/part-of: eventstorm
{{- end -}}

{{- define "eventstorm.containerSecurity" -}}
allowPrivilegeEscalation: false
capabilities:
  drop: [ALL]
{{- end -}}

{{- define "eventstorm.appPodSecurity" -}}
runAsNonRoot: true
runAsUser: 65532
runAsGroup: 65532
seccompProfile:
  type: RuntimeDefault
{{- end -}}

{{- define "eventstorm.mqtt" -}}
tcp://mosquitto.eventstorm-streaming.svc.cluster.local:1883
{{- end -}}

{{- define "eventstorm.kafka" -}}
redpanda-0.redpanda.eventstorm-streaming.svc.cluster.local:9092
{{- end -}}

{{- define "eventstorm.migrate" -}}
- name: migrate-db
  image: {{ include "eventstorm.image" (dict "root" . "name" "migrate") }}
  imagePullPolicy: {{ .Values.appImagePullPolicy }}
  args: [up]
  env:
    - name: DATABASE_URL
      valueFrom:
        secretKeyRef:
          name: eventstorm-postgres
          key: DATABASE_URL
  resources:
    requests: {cpu: 25m, memory: 24Mi}
    limits: {cpu: 200m, memory: 64Mi}
  securityContext:
    readOnlyRootFilesystem: true
    {{- include "eventstorm.containerSecurity" . | nindent 4 }}
{{- end -}}

{{- define "eventstorm.appProbes" -}}
startupProbe:
  httpGet: {path: /healthz, port: http}
  periodSeconds: 2
  failureThreshold: 30
readinessProbe:
  httpGet: {path: /readyz, port: http}
  periodSeconds: 3
  timeoutSeconds: 2
livenessProbe:
  httpGet: {path: /healthz, port: http}
  periodSeconds: 10
{{- end -}}

{{- define "eventstorm.mosquittoConfig" -}}
listener 1883
allow_anonymous true
persistence true
persistence_location /mosquitto/data/
autosave_interval 5
max_packet_size 16384
{{- end -}}

{{- define "eventstorm.image" -}}
{{- $root := .root -}}
{{- if or $root.Values.appImagePullSecret $root.Values.gitops -}}
{{- $image := required (printf "appImages.%s is required for GitOps and private image pulls" .name) (index $root.Values.appImages .name) -}}
{{- if not (regexMatch "^ghcr\\.io/[a-z0-9_./-]+@sha256:[a-f0-9]{64}$" $image) -}}
{{- fail (printf "appImages.%s must be a GHCR digest reference" .name) -}}
{{- end -}}
{{- $image | quote -}}
{{- else -}}
{{- printf "eventstorm-%s:%s" .name $root.Values.appImageTag | quote -}}
{{- end -}}
{{- end -}}

{{- define "eventstorm.pullSecret" -}}
{{- with .Values.appImagePullSecret }}
imagePullSecrets:
  - name: {{ . | quote }}
{{- end }}
{{- end -}}

{{- define "eventstorm.consoleOrigin" -}}
{{- $host := required "consoleAccess.host is required" .Values.consoleAccess.host -}}
{{- default (printf "https://%s" $host) .Values.consoleAccess.publicOrigin -}}
{{- end -}}
