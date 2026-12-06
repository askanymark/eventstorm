#!/bin/sh
set -eu

output=${1:?path to the release values file is required}
: "${GITHUB_REPOSITORY:?}" "${GITHUB_SHA:?}" "${GITHUB_ACTOR:?}" "${GHCR_TOKEN:?}"
owner=$(printf '%s' "${GITHUB_REPOSITORY%%/*}" | tr '[:upper:]' '[:lower:]')
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export DOCKER_CONFIG="$work/docker"
printf '%s' "$GHCR_TOKEN" | docker login ghcr.io -u "$GITHUB_ACTOR" --password-stdin
unset GHCR_TOKEN

printf '# Source commit %s\nappImages:\n' "$GITHUB_SHA" > "$work/images.yaml"
for app in fleet-api vehicle-simulator mqtt-ingestor telemetry-processor migrate fleet-web; do
    dockerfile="deploy/docker/$app.Dockerfile"
    if [ "$app" = fleet-web ]; then dockerfile=apps/fleet-web/Dockerfile; fi
    image="ghcr.io/$owner/eventstorm-$app"
    docker buildx build --push --platform linux/amd64 --file "$dockerfile" \
        --label "org.opencontainers.image.source=https://github.com/$GITHUB_REPOSITORY" \
        --label "org.opencontainers.image.revision=$GITHUB_SHA" \
        --tag "$image:$GITHUB_SHA" --metadata-file "$work/build.json" .
    digest=$(jq -er '."containerimage.digest" | select(test("^sha256:[a-f0-9]{64}$"))' "$work/build.json")
    printf '  %s: %s@%s\n' "$app" "$image" "$digest" >> "$work/images.yaml"
done
cp "$work/images.yaml" "$output"
