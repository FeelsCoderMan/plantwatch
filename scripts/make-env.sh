#!/usr/bin/env bash
# Creates the repo-root .env from .env.example, replacing every "dev-only-"
# placeholder under a "# REQUIRED:" line with a random secret. Never
# overwrites an existing .env. Docker Compose and every container read this
# one file.
set -euo pipefail

if [[ -e .env || -L .env ]]; then
  echo "skip   .env (already exists)"
  exit 0
fi

# Write to a temporary file and move it into place only when complete, so a
# failed or interrupted run never leaves a partial .env behind.
tmp=$(mktemp .env.XXXXXX)
trap 'rm -f "$tmp"' EXIT

required=false
generated=()
while IFS= read -r line || [[ -n "$line" ]]; do
  if [[ "$line" =~ ^#[[:space:]]*REQUIRED: ]]; then
    required=true
    printf '%s\n' "$line"
    continue
  fi
  if $required && [[ "$line" =~ ^([A-Z0-9_]+)=dev-only- ]]; then
    name="${BASH_REMATCH[1]}"
    secret=$(openssl rand -hex 24) # set -e stops here if openssl fails
    if [[ -z "$secret" ]]; then
      echo "make env: couldn't generate $name" >&2
      exit 1
    fi
    printf '%s=%s\n' "$name" "$secret"
    generated+=("$name")
  else
    printf '%s\n' "$line"
  fi
  required=false
done < .env.example > "$tmp"

mv "$tmp" .env
trap - EXIT

echo "create .env${generated[*]:+ (generated: ${generated[*]})}"
