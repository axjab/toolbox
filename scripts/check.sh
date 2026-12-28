#!/usr/bin/env bash
# Validate the inventory, the justfile/README interface and the Go code.
set -euo pipefail

ROOT=$(cd "$(dirname "$(readlink -f "${BASH_SOURCE[0]}")")/.." && pwd)

main() {
    cd "$ROOT"
    check_inventory
    check_scripts
    check_interface
    check_go
}

check_inventory() {
    bin/tool check
}

check_scripts() {
    local script
    for script in scripts/*.sh; do
        if [[ -f $script ]]; then
            bash -n "$script"
        fi
    done
}

# Keep the justfile header, help comments and README commands in sync.
check_interface() {
    local justfile=$ROOT/justfile
    local recipes header recipe
    recipes=$(just --justfile "$justfile" --summary)
    header=$(sed -n '/^#/!q; p' "$justfile")
    for recipe in $recipes; do
        if ! grep -qE "^#[[:space:]]+$recipe([[:space:]]|$)" <<<"$header"; then
            echo "justfile header does not list recipe: $recipe" >&2
            exit 1
        fi
        if [[ -z $(just --justfile "$justfile" --list --unsorted --no-aliases |
            sed -n "s/^    $recipe\\( [^#]*\\)\\? # \\(.*\\)/\\2/p") ]]; then
            echo "justfile recipe has no help comment: $recipe" >&2
            exit 1
        fi
    done
    check_readme_recipes "$recipes"
}

check_readme_recipes() {
    local recipes=$1 cited name
    local readme=$ROOT/README.md
    if ! grep -qE 'justfile|`just`' "$readme"; then
        echo "README.md does not mention just or the justfile" >&2
        exit 1
    fi
    cited=$(
        {
            grep -oE '`just [a-z][a-z0-9_-]*' "$readme" | sed 's/^`just //' || true
            awk '
                /^[[:space:]]*```/ { in_code = !in_code; next }
                in_code && /^[[:space:]]*just [a-z]/ { print $2 }
            ' "$readme"
        } | sort -u
    )
    for name in $cited; do
        if [[ " $recipes " != *" $name "* ]]; then
            echo "README.md names a missing just recipe: $name" >&2
            exit 1
        fi
    done
}

check_go() {
    local unformatted
    unformatted=$(gofmt -l cmd)
    if [[ -n $unformatted ]]; then
        echo "gofmt needed on:" >&2
        echo "$unformatted" >&2
        exit 1
    fi
    go vet ./...
    go test ./...
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
    main "$@"
fi
