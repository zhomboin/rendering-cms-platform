#!/usr/bin/env bash
set -euo pipefail

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
mkdir -p "$root/temp"
scratch=$(mktemp -d "$root/temp/mdx-import.XXXXXXXX")
trap 'rm -rf -- "$scratch"' EXIT
mkdir -p "$scratch/bin" "$scratch/posts"
export TEST_IMPORT_DIR="$scratch"
export PRODUCTION_ENV_FILE="$scratch/production.env"
export PATH="$scratch/bin:$PATH"
unset DATABASE_URL

cat > "$scratch/bin/docker" <<'DOCKER'
#!/usr/bin/env bash
set -euo pipefail
if [[ "$1" == compose ]]; then
  [[ "$2" == --env-file && "$3" == "$PRODUCTION_ENV_FILE" ]]
  if [[ "${*: -2}" == "config --environment" ]]; then cat "$3"; fi
  exit 0
fi
[[ "$1" == run ]]
printf '%s\n' "$@" > "$TEST_IMPORT_DIR/args"
printf '%s' "${DATABASE_URL:-}" > "$TEST_IMPORT_DIR/db"
DOCKER
chmod +x "$scratch/bin/docker"
importer=(bash "$root/scripts/ops/import-mdx.sh" --source "$scratch/posts")
"${importer[@]}" --dry-run
grep -Fxq -- '-dry-run' "$scratch/args"
[[ ! -s "$scratch/db" ]]
if "${importer[@]}" >/dev/null 2>&1; then exit 1; fi
touch "$PRODUCTION_ENV_FILE"
if "${importer[@]}" >/dev/null 2>&1; then exit 1; fi

test_url='postgres://example.invalid/test'
printf 'DATABASE_URL=%s\n' "$test_url" > "$PRODUCTION_ENV_FILE"
"${importer[@]}" --author-email author@example.invalid
grep -Fxq -- '-e' "$scratch/args"
grep -Fxq -- 'DATABASE_URL' "$scratch/args"
grep -Fxq -- 'author@example.invalid' "$scratch/args"
[[ "$(cat "$scratch/db")" == "$test_url" ]]
if grep -Fq -- "$test_url" "$scratch/args"; then exit 1; fi
