#!/usr/bin/env bash
# Creates the repo-root .env from .env.example, replacing every "dev-only-"
# placeholder under a "# REQUIRED:" line with a random secret. Docker Compose
# and every container read this one file.
#
# When .env already exists, it is never overwritten: only the variables it
# lacks (new ones from .env.example) are appended, each with its comment
# lines, secrets generated the same way. Existing lines are never changed.
set -euo pipefail

# Write to temporary files and move into place only when complete, so a
# failed or interrupted run never leaves a partial .env behind.
filled=$(mktemp .env.XXXXXX)
trap 'rm -f "$filled" "${merged:-}"' EXIT

# fill writes .env.example with its secrets generated, listing their names in
# the global array generated.
generated=()
fill() {
  local required=false line name secret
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
  done < .env.example
}
fill > "$filled"

if [[ ! -e .env && ! -L .env ]]; then
  mv "$filled" .env
  echo "create .env${generated[*]:+ (generated: ${generated[*]})}"
  exit 0
fi

# .env exists: append the variables it lacks, each after its comment lines.
# A symlinked .env is updated where it points, and stays a link.
dest=.env
if [[ -L .env ]]; then
  dest=$(readlink -f .env)
fi
merged=$(mktemp "$(dirname "$dest")/.env.XXXXXX")
cp .env "$merged"
added=()
comments=()
while IFS= read -r line || [[ -n "$line" ]]; do
  if [[ "$line" =~ ^# ]]; then
    comments+=("$line")
    continue
  fi
  if [[ "$line" =~ ^([A-Z0-9_]+)= ]]; then
    name="${BASH_REMATCH[1]}"
    if ! grep -q "^${name}=" .env; then
      if [[ ${#added[@]} -eq 0 ]]; then
        printf '\n# --- Added by make env from .env.example ---\n' >> "$merged"
      fi
      printf '%s\n' "${comments[@]}" "$line" >> "$merged"
      added+=("$name")
    fi
  fi
  comments=()
done < "$filled"

if [[ ${#added[@]} -eq 0 ]]; then
  echo "skip   .env (already has every variable)"
  exit 0
fi
mv "$merged" "$dest"
echo "update .env (added: ${added[*]})"
