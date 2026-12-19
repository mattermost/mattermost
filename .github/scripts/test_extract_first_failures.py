#!/usr/bin/env python3
"""Tests for extract_first_failures.py."""

import json
import os
import subprocess
import sys
import tempfile
import unittest

import extract_first_failures as ff

HERE = os.path.dirname(os.path.abspath(__file__))
SCRIPT = os.path.join(HERE, "extract_first_failures.py")
# Real output of `gotestsum --rerun-fails=3` (v1.13.0) for a package with a
# top-level test and a subtest that each fail once, a test that always fails,
# and passing tests.
FIXTURE = os.path.join(HERE, "testdata", "gotestsum-rerun-fails.json")


def _event(action, test, output=None, package="pkg"):
    event = {"Action": action, "Package": package, "Test": test}
    if output is not None:
        event["Output"] = output
    return json.dumps(event)


class ExtractTest(unittest.TestCase):
    def test_real_gotestsum_rerun_log(self):
        with open(FIXTURE, encoding="utf-8") as f:
            failures = ff.extract(f)

        self.assertEqual(
            [(f["package"], f["test"]) for f in failures],
            [
                ("example.com/flaky", "TestTopLevelFlaky"),
                ("example.com/flaky", "TestParent/FlakySub"),
            ],
        )
        self.assertIn("flaky_test.go:19: expected 1, got 2", failures[0]["output"])
        self.assertIn("setting up top-level", failures[0]["output"])
        self.assertIn("flaky_test.go:28: subtest assertion failed", failures[1]["output"])
        for failure in failures:
            self.assertNotIn("always broken", failure["output"])

    def test_keeps_first_failed_attempt_when_failing_several_times(self):
        lines = [
            _event("output", "TestA", "first failure\n"),
            _event("fail", "TestA"),
            _event("output", "TestA", "second failure\n"),
            _event("fail", "TestA"),
            _event("output", "TestA", "passing run\n"),
            _event("pass", "TestA"),
        ]
        self.assertEqual(
            ff.extract(lines),
            [{"package": "pkg", "test": "TestA", "output": "first failure\n"}],
        )

    def test_same_test_name_in_different_packages_is_kept_apart(self):
        lines = [
            _event("output", "TestA", "pkg1 failure\n", package="pkg1"),
            _event("fail", "TestA", package="pkg1"),
            _event("output", "TestA", "pkg2 output\n", package="pkg2"),
            _event("pass", "TestA", package="pkg2"),
        ]
        self.assertEqual(ff.extract(lines), [])

        lines += [
            _event("output", "TestA", "pkg2 failure\n", package="pkg2"),
            _event("fail", "TestA", package="pkg2"),
            _event("pass", "TestA", package="pkg1"),
            _event("pass", "TestA", package="pkg2"),
        ]
        self.assertEqual(
            [(f["package"], f["output"]) for f in ff.extract(lines)],
            [("pkg1", "pkg1 failure\n"), ("pkg2", "pkg2 failure\n")],
        )

    def test_skipped_retry_is_not_flaky_and_its_output_is_dropped(self):
        lines = [
            _event("output", "TestA", "skipped run\n"),
            _event("skip", "TestA"),
            _event("output", "TestA", "real failure\n"),
            _event("fail", "TestA"),
            _event("skip", "TestA"),
        ]
        self.assertEqual(ff.extract(lines), [])

        lines.append(_event("pass", "TestA"))
        self.assertEqual(ff.extract(lines)[0]["output"], "real failure\n")

    def test_pass_before_failure_is_not_a_pass_on_retry(self):
        lines = [
            _event("pass", "TestP/A"),
            _event("output", "TestP/A", "failed on retry\n"),
            _event("fail", "TestP/A"),
            _event("fail", "TestP/A"),
        ]
        self.assertEqual(ff.extract(lines), [])

    def test_only_deepest_nested_subtest_is_reported(self):
        lines = []
        for action in ("fail", "pass"):
            for test in ("TestA/b/c", "TestA/b", "TestA"):
                lines.append(_event(action, test))
        self.assertEqual([f["test"] for f in ff.extract(lines)], ["TestA/b/c"])

    def test_sibling_with_shared_prefix_is_not_treated_as_subtest(self):
        lines = [
            _event("output", "TestA", "a failed\n"),
            _event("fail", "TestA"),
            _event("output", "TestAB", "ab failed\n"),
            _event("fail", "TestAB"),
            _event("pass", "TestA"),
            _event("pass", "TestAB"),
        ]
        self.assertEqual([f["test"] for f in ff.extract(lines)], ["TestA", "TestAB"])

    def test_output_is_cut_to_the_tail(self):
        lines = [
            _event("output", "TestA", "x" * ff.MAX_OUTPUT_CHARS),
            _event("output", "TestA", "the assertion\n"),
            _event("fail", "TestA"),
            _event("pass", "TestA"),
        ]
        output = ff.extract(lines)[0]["output"]
        self.assertEqual(len(output), ff.MAX_OUTPUT_CHARS)
        self.assertTrue(output.endswith("the assertion\n"))

    def test_ignores_package_events_and_malformed_lines(self):
        lines = [
            "not json",
            "",
            json.dumps({"Action": "output", "Package": "pkg", "Output": "FAIL\n"}),
            json.dumps({"Action": "fail", "Package": "pkg"}),
            _event("output", "TestA", "boom\n"),
            _event("fail", "TestA"),
            _event("pass", "TestA"),
        ]
        self.assertEqual([f["test"] for f in ff.extract(lines)], ["TestA"])


class MarkdownTest(unittest.TestCase):
    def test_fence_is_longer_than_backticks_in_output(self):
        md = ff.to_markdown(
            [{"package": "pkg", "test": "TestA", "output": "got ```code```\n"}], 0
        )
        self.assertIn("````\ngot ```code```\n````", md)

    def test_mentions_omitted_tests(self):
        md = ff.to_markdown([{"package": "pkg", "test": "TestA", "output": ""}], 3)
        self.assertIn("3 more test(s)", md)


class CliTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.out = os.path.join(self.tmp.name, "first-failures.json")
        self.summary = os.path.join(self.tmp.name, "summary.md")

    def run_script(self, input_path):
        return subprocess.run(
            [sys.executable, SCRIPT, input_path, self.out, self.summary],
            capture_output=True,
            text=True,
            check=True,
        )

    def test_writes_json_and_summary(self):
        with open(self.summary, "w", encoding="utf-8") as f:
            f.write("earlier step output\n")

        self.run_script(FIXTURE)

        with open(self.out, encoding="utf-8") as f:
            failures = json.load(f)
        self.assertEqual(
            [f["test"] for f in failures], ["TestTopLevelFlaky", "TestParent/FlakySub"]
        )
        with open(self.summary, encoding="utf-8") as f:
            summary = f.read()
        self.assertTrue(summary.startswith("earlier step output\n"))
        self.assertIn("### `TestTopLevelFlaky`", summary)
        self.assertIn("expected 1, got 2", summary)
        self.assertIn("### `TestParent/FlakySub`", summary)

    def test_caps_number_of_tests(self):
        path = os.path.join(self.tmp.name, "many.json")
        with open(path, "w", encoding="utf-8") as f:
            for i in range(ff.MAX_TESTS + 5):
                f.write(_event("fail", f"Test{i}") + "\n")
                f.write(_event("pass", f"Test{i}") + "\n")

        self.run_script(path)

        with open(self.out, encoding="utf-8") as f:
            self.assertEqual(len(json.load(f)), ff.MAX_TESTS)
        with open(self.summary, encoding="utf-8") as f:
            self.assertIn("5 more test(s)", f.read())

    def test_missing_input_writes_empty_list_and_no_summary(self):
        self.run_script(os.path.join(self.tmp.name, "missing.json"))

        with open(self.out, encoding="utf-8") as f:
            self.assertEqual(json.load(f), [])
        self.assertFalse(os.path.exists(self.summary))


if __name__ == "__main__":
    unittest.main()
