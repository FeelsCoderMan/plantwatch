#!/usr/bin/env bash
# Creates each app's .env from its .env.example (never overwrites an existing
# .env) and fills every empty variable marked "# REQUIRED:" with a random secret.
# Then links the repo-root .env to backend/.env, so Docker Compose substitutes
# ${...} from the same file the containers read: one source of truth.
set -euo pipefail

for example in backend/.env.example frontend/.env.example; do
  [[ -f "$example" ]] || continue
  target="${example%.example}"
  if [[ -f "$target" ]]; then
    echo "skip   $target (already exists)"
    continue
  fi

  required=false
  generated=()
  while IFS= read -r line || [[ -n "$line" ]]; do
    if [[ "$line" =~ ^#[[:space:]]*REQUIRED: ]]; then
      required=true
      printf '%s\n' "$line"
      continue
    fi
    if $required && [[ "$line" =~ ^([A-Z0-9_]+)=$ ]]; then
      printf '%s=%s\n' "${BASH_REMATCH[1]}" "$(openssl rand -hex 24)"
      generated+=("${BASH_REMATCH[1]}")
    else
      printf '%s\n' "$line"
    fi
    required=false
  done < "$example" > "$target"

  echo "create $target${generated[*]:+ (generated: ${generated[*]})}"
done

if [[ -e .env || -L .env ]]; then
  echo "skip   .env (already exists)"
else
  ln -s backend/.env .env
  echo "link   .env -> backend/.env"
fi
