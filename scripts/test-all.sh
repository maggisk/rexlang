#!/usr/bin/env bash
# Runs every test in the repo. Go tests are never taken from the cache, because
# the conformance suite runs the compiler as a separate program.
set -uo pipefail

cd "$(dirname "$0")/.."

if ! command -v node >/dev/null; then
    echo "The browser half of the tests runs on Node.js, but 'node' was not found on your PATH."
    exit 1
fi

# Runs a command and stops it, with everything it started, when it takes longer
# than it should. macOS has no timeout command. Go tests have their own limit.
native_limit=300
with_limit() {
    perl -e '
        my $limit = shift;
        my $pid = fork // die "cannot fork: $!";
        if (!$pid) { setpgrp; exec @ARGV; die "cannot run $ARGV[0]: $!" }
        my $stop = sub { kill "KILL", -$pid; print STDERR shift; exit 1 };
        $SIG{INT} = $SIG{TERM} = sub { $stop->("stopped\n") };
        $SIG{ALRM} = sub { $stop->("timed out after $limit seconds\n") };
        alarm $limit;
        waitpid $pid, 0;
        exit($? ? 1 : 0);
    ' "$native_limit" "$@"
}

# Every program that is compiled here also has its typed tree and IR checked for
# mistakes of the compiler. Go tests ask for that themselves.
export REX_VERIFY=1

failed=()

run() {
    local name=$1
    shift
    echo "=== $name ==="
    "$@" || failed+=("$name")
    echo ""
}

user_modules() {
    (cd examples/user_modules && with_limit ../../rex --test src/Tests.rex)
}

# .browser.rex files have no native version
stdlib_files=()
while IFS= read -r file; do
    stdlib_files+=("$file")
done < <(find internal/stdlib/rexfiles -name '*.rex' ! -name '*.browser.rex' | sort)

run "Examples" with_limit ./rex --test examples/*.rex
run "Example with user modules" user_modules
run "Stdlib" with_limit ./rex --test "${stdlib_files[@]}"
run "Go tests" go test -count=1 ./...

if [ ${#failed[@]} -eq 0 ]; then
    echo "All tests passed."
else
    echo "FAILED:"
    printf '  %s\n' "${failed[@]}"
    exit 1
fi
