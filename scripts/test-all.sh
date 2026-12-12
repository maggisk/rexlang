#!/usr/bin/env bash
# Runs every test in the repo. Go tests are never taken from the cache, because
# the conformance suite runs the compiler as a separate program.
set -uo pipefail

cd "$(dirname "$0")/.."

if ! command -v node >/dev/null; then
    echo "The browser half of the tests runs on Node.js, but 'node' was not found on your PATH."
    exit 1
fi

failed=()

run() {
    local name=$1
    shift
    echo "=== $name ==="
    "$@" || failed+=("$name")
    echo ""
}

user_modules() {
    (cd examples/user_modules && ../../rex --test src/Tests.rex)
}

# .browser.rex files have no native version
stdlib_files=()
while IFS= read -r file; do
    stdlib_files+=("$file")
done < <(find internal/stdlib/rexfiles -name '*.rex' ! -name '*.browser.rex' | sort)

run "Examples" ./rex --test examples/*.rex
run "Example with user modules" user_modules
run "Stdlib" ./rex --test "${stdlib_files[@]}"
run "Go tests" go test -count=1 ./...

if [ ${#failed[@]} -eq 0 ]; then
    echo "All tests passed."
else
    echo "FAILED:"
    printf '  %s\n' "${failed[@]}"
    exit 1
fi
