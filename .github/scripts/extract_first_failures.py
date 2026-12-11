#!/usr/bin/env python3
"""Extract the first failed attempt's output for tests that passed on retry.

Reads a gotestsum JSON event log (as written by `gotestsum --rerun-fails`,
which appends every attempt to the same file), finds the tests that both
failed and later passed, and keeps the output of their first failed attempt.

Usage:
    extract_first_failures.py GOTESTSUM_JSON OUTPUT_JSON [SUMMARY_MD]

OUTPUT_JSON receives a list of {package, test, output}. If SUMMARY_MD is
given and any test passed on retry, a markdown rendering is appended to it
(e.g. $GITHUB_STEP_SUMMARY).
"""

import json
import re
import sys

MAX_OUTPUT_CHARS = 6000
# Keeps the step summary under GitHub's 1 MiB limit and the webhook payload small.
MAX_TESTS = 30


def extract(lines):
    running = {}
    first_fail = {}
    passed = set()

    for line in lines:
        try:
            event = json.loads(line)
        except ValueError:
            continue
        if not isinstance(event, dict) or not event.get("Test"):
            continue

        key = (event.get("Package", ""), event["Test"])
        action = event.get("Action")
        if action == "output":
            running.setdefault(key, []).append(event.get("Output", ""))
        elif action == "fail":
            output = "".join(running.pop(key, []))
            first_fail.setdefault(key, output[-MAX_OUTPUT_CHARS:])
        elif action in ("pass", "skip"):
            running.pop(key, None)
            if action == "pass" and key in first_fail:
                passed.add(key)

    flaky = [key for key in first_fail if key in passed]

    # A failing subtest also fails its parent; report only the deepest test.
    flaky_set = set(flaky)
    deepest = [
        (pkg, test)
        for pkg, test in flaky
        if not any(
            other_pkg == pkg and other.startswith(test + "/")
            for other_pkg, other in flaky_set
        )
    ]

    return [
        {"package": pkg, "test": test, "output": first_fail[(pkg, test)]}
        for pkg, test in deepest
    ]


def to_markdown(failures, omitted):
    lines = ["## First-attempt output of tests that passed on retry", ""]
    for failure in failures:
        output = failure["output"].rstrip("\n")
        longest_backticks = max((len(m) for m in re.findall(r"`+", output)), default=0)
        fence = "`" * max(3, longest_backticks + 1)
        lines += [
            f"### `{failure['test']}`",
            f"Package: `{failure['package']}`",
            "",
            fence,
            output,
            fence,
            "",
        ]
    if omitted:
        lines += [f"_{omitted} more test(s) passed on retry; see the job's gotestsum.json artifact._", ""]
    return "\n".join(lines)


def main(argv):
    if len(argv) not in (3, 4):
        print(__doc__, file=sys.stderr)
        return 2

    try:
        with open(argv[1], encoding="utf-8", errors="replace") as f:
            failures = extract(f)
    except FileNotFoundError:
        print(f"{argv[1]} not found; no first-attempt output to report", file=sys.stderr)
        failures = []

    omitted = max(0, len(failures) - MAX_TESTS)
    failures = failures[:MAX_TESTS]

    with open(argv[2], "w", encoding="utf-8") as f:
        json.dump(failures, f)

    if len(argv) == 4 and failures:
        with open(argv[3], "a", encoding="utf-8") as f:
            f.write(to_markdown(failures, omitted))

    print(f"Found {len(failures) + omitted} test(s) that passed on retry")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
