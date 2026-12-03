#!/usr/bin/env bash
# Decide the default-checks job result from one go test -json run.
#
# Usage: default-checks-result.sh RESULTS STATUS
#
# A package with no test files emits "Action":"skip" and no "Test" field.
# That event does not fail the job. A skipped test emits both keys on one
# line. go test -json currently writes Time, Action, Package, then Test.
# The match below accepts either key order on that line, so a future encoder
# that reorders keys still counts a named skip. A non-zero STATUS still
# fails the job when no test was skipped.
#
# Named skips are allowed when the test output cites the slow browser gate
# (constitution: default go test ./... must not run browser integration).

set -eu

if [[ $# -ne 2 ]]; then
  echo "usage: default-checks-result.sh RESULTS STATUS" >&2
  exit 2
fi

results=$1
status=$2

slow_skip_reason='browser test; go test -tags slow'

if grep -E '"Action":"skip".*"Test":|"Test":.*"Action":"skip"' "$results" >/dev/null; then
  if command -v python3 >/dev/null 2>&1; then
    if ! python3 - "$results" "$slow_skip_reason" <<'PY'
import json
import sys

path, reason = sys.argv[1], sys.argv[2]
output_by_test = {}
skipped = []
with open(path, encoding="utf-8") as f:
    for line in f:
        line = line.strip()
        if not line:
            continue
        try:
            ev = json.loads(line)
        except json.JSONDecodeError:
            continue
        test = ev.get("Test")
        if not test:
            continue
        if ev.get("Action") == "output" and ev.get("Output"):
            output_by_test.setdefault(test, []).append(ev["Output"])
        if ev.get("Action") == "skip":
            skipped.append(test)

for test in skipped:
    blob = "".join(output_by_test.get(test, []))
    if reason not in blob:
        print(f"disallowed test skip: {test}", file=sys.stderr)
        sys.exit(1)
PY
    then
      echo "A check was skipped"
      exit 1
    fi
  else
    echo "A check was skipped"
    exit 1
  fi
fi

exit "$status"