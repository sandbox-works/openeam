#!/usr/bin/env bash
# Runs the tests of internal/server with -race in several processes at the
# same time and checks that every test ran exactly once; otherwise, and if
# a test fails, it ends with an error.
#
#   tools/test-race.sh -short      stage 2, with the shortened tests
#   tools/test-race.sh             stage 3, all tests in full
#   PARTS=4 tools/test-race.sh …   number of processes (default 5)
#
# Further arguments go to the test program (-short becomes -test.short).
# EA_STORE=json works as with go test.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
parts=${PARTS:-5}
[[ $parts =~ ^[1-9][0-9]?$ ]] || { echo "PARTS must be a number from 1 to 99, not '$parts'" >&2; exit 2; }
args=()
for a in "$@"; do
	if [[ $a == -short ]]; then a=-test.short; fi
	args+=("$a")
done

# The slowest tests are spread first, one per process; a name missing here
# only costs time, never a test.
slow='TestIsolationCheckCatchesLeak
TestTenantIsolation
TestExportRoundTrip
TestGapsCurrentStateUnchanged
TestManyTenantsConcurrently
TestTenantClosedDuringRequest
TestRightsPerEndpoint
TestDependencyGraphWithInitiatives
TestCompareEdgeCases
TestNoRawKeysInTexts'

work=$(mktemp -d)
pids=()
# shellcheck disable=SC2317 # called by trap
cleanup() {
	for p in "${pids[@]}"; do kill "$p" 2>/dev/null || true; done
	rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

go test -race -c -o "$work/server.test" ./internal/server
cd internal/server
"$work/server.test" -test.list '^(Test|Example|Fuzz)' | grep -E '^(Test|Example|Fuzz)' | sort >"$work/all"
{ grep -xF "$slow" "$work/all" || true; grep -vxF "$slow" "$work/all" || true; } |
	awk -v n="$parts" -v d="$work" '{ print > (d "/part" (NR - 1) % n) }'

start=$SECONDS
for ((i = 0; i < parts; i++)); do
	[[ -s $work/part$i ]] || continue
	"$work/server.test" -test.v=test2json -test.timeout 40m "${args[@]}" \
		-test.run "^($(paste -sd'|' "$work/part$i"))\$" >"$work/log$i" 2>&1 &
	pids[i]=$!
done
failed=0
for i in "${!pids[@]}"; do
	code=0
	wait "${pids[i]}" || code=$?
	unset "pids[i]"
	echo "part $((i + 1)): $(wc -l <"$work/part$i") tests, exit $code, $((SECONDS - start)) s"
	if ((code != 0)); then
		failed=1
		tr -d '\026' <"$work/log$i" | grep -vE '^ *(=== |--- (PASS|SKIP))' | tail -n 200
	fi
done

# Exactly once: the finished top-level tests of all processes against the
# list of the test program, repeated names stay visible.
for l in "$work"/log*; do go tool test2json <"$l"; done |
	sed -nE 's/.*"Action":"(pass|fail|skip)".*"Test":"([^"/]+)".*/\2/p' | sort >"$work/ran"
if ! diff "$work/all" "$work/ran" >"$work/diff"; then
	echo "not every test of internal/server ran exactly once (< missing, > too often):" >&2
	head -n 50 "$work/diff" >&2
	exit 1
fi
((failed == 0)) || { echo "tests failed" >&2; exit 1; }
echo "ok: $(wc -l <"$work/all") tests of internal/server, each exactly once, $((SECONDS - start)) s"
