#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
# Only render configuration. Never access a Docker daemon or start services.
export POSTGRES_PASSWORD=local-render-test
export SUB2API_MEDIA_IMAGE_SOURCES=16,29
export SUB2API_MEDIA_VIDEO_SOURCES=28
unset SUB2API_MEDIA_IMAGE_REF
for base in docker-compose.local.yml docker-compose.yml; do
  args=(compose --env-file /dev/null -f "$base" -f docker-compose.media.yml config)
  if docker "${args[@]}" --quiet 2>/dev/null; then
    echo 'Missing image reference was accepted' >&2
    exit 1
  fi
  SUB2API_MEDIA_IMAGE_REF=sub2api-local:media-test docker "${args[@]}" --format json | python3 -c '
import json, sys
config = json.load(sys.stdin)["services"]
app = config["sub2api"]
assert app["image"] == "sub2api-local:media-test"
assert app["pull_policy"] == "never"
assert app["environment"]["SUB2API_MEDIA_IMAGE_SOURCES"] == "16,29"
assert app["environment"]["SUB2API_MEDIA_VIDEO_SOURCES"] == "28"
assert any(v["target"] == "/app/data" for v in app["volumes"])
assert "postgres" in config and "redis" in config
'
  echo "PASS $base"
done
