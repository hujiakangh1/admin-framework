#!/usr/bin/env bash
# Builds the Windows package for the test environment from the committed code.
#   bash deploy/test/build-package.sh [output directory]
# Needs git, go, node, pnpm and python3. Never changes the working tree.
set -euo pipefail

repo=$(git rev-parse --show-toplevel)
out=$(realpath -m "${1:-$repo/../gva-test-package}")
commit=$(git -C "$repo" rev-parse HEAD)
version="test-$(TZ=Asia/Shanghai date +%Y%m%d-%H%M%S)-${commit:0:8}"
work=$(mktemp -d)
trap 'chmod -R u+w "$work"; rm -rf "$work"' EXIT
git -C "$repo" archive HEAD server web deploy | tar -x -C "$work"

package="$out/gva-$version"
mkdir -p "$package/app/server"

(
  cd "$work/server"
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 GOFLAGS=-mod=mod go build -trimpath \
    -ldflags "-s -w -X main.version=$version -X main.gitCommit=$commit" \
    -o "$package/app/server/gva-server.exe" .
) &
backend=$!
(
  cd "$work/web"
  pnpm install --frozen-lockfile --reporter=silent
  NODE_OPTIONS=--max-old-space-size=6144 pnpm run build >/dev/null
)
wait "$backend"

cp -r "$work/server/resource" "$package/app/server/"
cp -r "$work/web/dist" "$package/app/web"
# The test backend listens on 8890, so it can never be mistaken for production.
sed 's/127\.0\.0\.1:8888/127.0.0.1:8890/g' "$work/deploy/iis/web.config" > "$package/app/web/web.config"
[ "$(grep -c '127\.0\.0\.1:8890' "$package/app/web/web.config")" -ge 3 ]
cp "$work/deploy/config/config.production.yaml.template" "$work"/deploy/test/*.ps1 "$package/"
printf '{"version":"%s","gitCommit":"%s"}\n' "$version" "$commit" > "$package/app/build-info.json"

python3 - "$out" "gva-$version" <<'PY'
import shutil, sys
print(shutil.make_archive(f"{sys.argv[1]}/{sys.argv[2]}", "zip", sys.argv[1], sys.argv[2]))
PY
