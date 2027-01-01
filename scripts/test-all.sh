#!/usr/bin/env bash

set -euo pipefail

modules=()
while IFS= read -r module; do
  modules+=("${module}")
done < <(
  awk '
    $1 == "use" && $2 == "(" {
      in_use = 1
      next
    }
    $1 == "use" && $2 != "(" {
      path = $2
      sub(/^\.\//, "", path)
      print path
      next
    }
    in_use && $1 == ")" {
      in_use = 0
      next
    }
    in_use && NF > 0 {
      path = $1
      sub(/^\.\//, "", path)
      print path
    }
  ' go.work
)

if [ "${#modules[@]}" -eq 0 ]; then
  echo "no workspace modules found in go.work" >&2
  exit 1
fi

profile=$(mktemp "${TMPDIR:-/tmp}/go-kit-cover.XXXXXX")
trap 'rm -f "$profile"' EXIT

if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
  printf '### Module coverage\n\n| Module | Statements |\n| --- | ---: |\n' >> "$GITHUB_STEP_SUMMARY"
fi

for module in "${modules[@]}"; do
  echo "==> go test ./${module}/..."
  (
    cd "${module}"
    go test -coverprofile="$profile" ./...
    # A profile with only the mode header has no statements to measure.
    if [[ $(wc -l < "$profile") -eq 1 ]]; then
      coverage="N/A (no statements)"
    else
      coverage=$(go tool cover -func="$profile" | awk '$1 == "total:" {print $NF}')
    fi
    echo "Coverage for $module: $coverage"
    if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
      printf '| `%s` | %s |\n' "$module" "$coverage" >> "$GITHUB_STEP_SUMMARY"
    fi
  )
done
