#!/usr/bin/env bash
# Linux: preview prerequisites by default. A live launch must be explicit.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
export PATH="$here:$PATH:${CARGO_HOME:-$HOME/.cargo}/bin:$HOME/.local/bin${CARGO_INSTALL_ROOT:+:$CARGO_INSTALL_ROOT/bin}:/home/linuxbrew/.linuxbrew/bin:/usr/local/bin:/usr/bin:/bin"
failed=0
for bin in rustc cargo rustfmt loco git curl python3 cc; do
  if command -v "$bin" >/dev/null; then
    if version=$("$bin" --version); then
      echo "${version%%$'\n'*}"
    else
      failed=1
    fi
  else
    echo "Missing: $bin" >&2
    failed=1
  fi
done
if ! test -x "$here/../harness" || ! test -x "$here/gcoder-check"; then
  echo "Build harness and check gcoder-check executable permissions." >&2
  failed=1
fi
python3 -c 'import socket; socket.create_server(("127.0.0.1",5150)).close()'
if (( failed )); then exit 1; fi
case ${1:-} in
  "") echo "Preflight only. Check SQLite/build dependencies and gateway rates before launch."; exit 0 ;;
  --live) url=https://gateway.respan.ai/v1; model=deepseek/deepseek-flash ;;
  --live-pass-through) url=https://api.respan.ai/api/deepseek/v1; model=deepseek-flash ;;
  *) echo "Expected no args, --live or --live-pass-through" >&2; exit 2 ;;
esac
: "${RESPAN_API_KEY:?Set RESPAN_API_KEY in the environment}"
project=$(mktemp -d "${TMPDIR:-/tmp}/gcoder-notes.XXXXXXXX")
echo "Fresh workspace: $project"
allowed=()
while IFS= read -r command; do
  allowed+=(--allow-command "$command")
done < "$here/commands.txt"
# Ignore the launch-directory .env. Allow web tools without a second paid key.
export SEARCH_PROVIDER=keyless
exec "$here/../harness" run "$project" --env-file /dev/null --allow-paid \
  --base-url "$url" --model "$model" --thinking auto --decisions auto --strict-shell \
  --command-timeout 30m --max-turns 150 --budget-usd 5 "${allowed[@]}" \
  --prompt "$(cat "$here/task.md" "$here/commands.txt")"
