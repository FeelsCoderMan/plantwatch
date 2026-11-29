#!/usr/bin/env bash
# Writes a fresh repo-root .env from .env.example, replacing every "dev-only-"
# placeholder under a "# REQUIRED:" line with a random secret. Docker Compose
# and every container read this one file.
#
# Postgres keeps the password it was first created with, so new secrets only
# work against new databases. When there is anything to replace (an existing
# .env, or the stack's containers and volumes), make env lists it and asks
# first; on yes it removes the stack's containers and volumes and writes the
# new .env, on anything else it changes nothing.
set -euo pipefail

# The Compose project, read from docker-compose.yml's "name:" so it is
# written once.
project=$(sed -n 's/^name:[[:space:]]*//p' docker-compose.yml)
if [[ -z "$project" ]]; then
  echo "make env: docker-compose.yml has no name:" >&2
  exit 1
fi

# Without Docker there is no way to tell whether old databases exist, and a new
# .env against them fails at sign-in to Postgres; so stop before changing
# anything.
if ! docker info >/dev/null 2>&1; then
  echo "make env: can't reach Docker; start it and run make env again" >&2
  exit 1
fi

# The stack's containers and volumes, found by the label Compose puts on them.
# Read loops rather than mapfile, which macOS's bash 3.2 lacks.
label="label=com.docker.compose.project=$project"
containers=()
while IFS= read -r id; do containers+=("$id"); done < <(docker ps -aq --filter "$label")
volumes=()
while IFS= read -r name; do volumes+=("$name"); done < <(docker volume ls -q --filter "$label")

if [[ -e .env || -L .env || ${#containers[@]} -gt 0 || ${#volumes[@]} -gt 0 ]]; then
  echo "make env writes a new .env with new secrets. Databases keep their old"
  echo "passwords, so this also deletes the $project stack's data:"
  if [[ -e .env || -L .env ]]; then
    echo "  overwrite .env"
  fi
  if [[ ${#containers[@]} -gt 0 ]]; then
    echo "  remove ${#containers[@]} $project container(s)"
  fi
  if [[ ${#volumes[@]} -gt 0 ]]; then
    for v in "${volumes[@]}"; do
      echo "  remove volume $v"
    done
  fi
  # printf, not read -p: read shows its prompt only on a terminal, and a
  # native Windows make can hand the script a pipe.
  printf 'Continue? [y/N] '
  read -r answer || answer=""
  if [[ "$answer" != [yY] ]]; then
    echo "make env: nothing changed"
    exit 1
  fi
fi

# Write to a temporary file and move it into place only when complete, so a
# failed or interrupted run never leaves a partial .env behind.
filled=$(mktemp .env.XXXXXX)
trap 'rm -f "$filled"' EXIT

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

if [[ ${#containers[@]} -gt 0 ]]; then
  docker rm -f "${containers[@]}" >/dev/null
  echo "remove ${#containers[@]} container(s)"
fi
if [[ ${#volumes[@]} -gt 0 ]]; then
  docker volume rm "${volumes[@]}" >/dev/null
  echo "remove ${#volumes[@]} volume(s)"
fi
rm -f .env
mv "$filled" .env
echo "create .env${generated[*]:+ (generated: ${generated[*]})}"
