"""Software requirements: the file, the tables generated from it, and the drift check."""

import io
import json
import os
import tempfile
import unittest
from contextlib import redirect_stdout
from datetime import date

from release_docs import __main__ as cli
from release_docs import browsers, release_docs_pr, requirements
from release_docs.result import Result
from release_docs.versions import Version

from .fakes import FakeGitHub
from .test_tasks import ESR, real_docs

TODAY = date(2026, 12, 2)


def docs():
    files = real_docs()
    return files[requirements.PAGE], files[requirements.DATA]


def strings(**values):
    """server/i18n/en.json with the unsupported-browser minimums (the file's by default)."""
    versions = {"chrome": 156, "edge": 156, "firefox": 153, "safari": 27, **values}
    return json.dumps([{"id": browsers.STRING_ID.format(k), "translation": f"Version {v}+"} for k, v in versions.items()]
                      + [{"id": "other", "translation": "x"}])


def data_of(text):
    data, problems = requirements.load(text)
    assert not problems, problems
    return data


class GeneratorTest(unittest.TestCase):
    def test_the_page_is_what_the_file_generates(self):
        page, text = docs()
        generated, problems = requirements.generate(page, data_of(text))
        self.assertEqual(problems, [])
        self.assertEqual(generated, page)

    def test_running_twice_changes_nothing(self):
        page, text = docs()
        changed = text.replace("self_hosted: 156\n    cloud: 156\n  - browser: Firefox",
                               "self_hosted: 158\n    cloud: 158\n  - browser: Firefox")
        once, _ = requirements.generate(page, data_of(changed))
        twice, _ = requirements.generate(once, data_of(changed))
        self.assertNotEqual(once, page)
        self.assertEqual(twice, once)

    def test_only_the_text_between_markers_changes(self):
        page, text = docs()
        generated, _ = requirements.generate(page, data_of(text.replace("- Oracle Linux 9+\n", "")))
        outside = requirements.MARKER.sub("", page)
        self.assertEqual(requirements.MARKER.sub("", generated), outside)
        self.assertIn("Red Hat Enterprise Linux 9+.{/* requirements:end */}", generated)

    def test_each_changed_row_is_listed(self):
        page, text = docs()
        changed = text.replace("self_hosted: 156\n    cloud: 156\n  - browser: Firefox",
                               "self_hosted: 158\n    cloud: 158\n  - browser: Firefox").replace("chrome: 156", "chrome: 158")
        generated, _ = requirements.generate(page, data_of(changed))
        self.assertEqual(requirements.changed_rows(page, generated), [
            "PC web, Chrome: v156+, v156+ → v158+, v158+",
            "Mobile web, iOS: iOS 18.0+ with Safari 18+ or Chrome 156+ → iOS 18.0+ with Safari 18+ or Chrome 158+",
            "Mobile web, Android: Android 11+ with Chrome 156+ → Android 11+ with Chrome 158+",
        ])

    def test_broken_markers_leave_the_page_alone(self):
        page, text = docs()
        broken = page.replace("{/* requirements:end */}\n\nThough not officially", "\n\nThough not officially", 1)
        generated, problems = requirements.generate(broken, data_of(text))
        self.assertEqual(generated, broken)
        self.assertTrue(any("requirements:start and" in p for p in problems), problems)
        unknown = page.replace("requirements:start browsers", "requirements:start browser")
        _, problems = requirements.generate(unknown, data_of(text))
        self.assertIn(f"{requirements.PAGE} has a marker for an unknown section `browser`", problems)
        self.assertIn(f"{requirements.PAGE} has no `browsers` marker pair", problems)

    def test_a_file_missing_a_section_is_a_problem(self):
        _, text = docs()
        data, problems = requirements.load(text.replace("browsers:", "browser_list:"))
        self.assertIsNone(data)
        self.assertEqual(problems, [f"{requirements.DATA} has no `browsers` section"])
        self.assertIn("not valid YAML", requirements.load("a: [")[1][0])


class EsrRowTest(unittest.TestCase):
    def rows(self, text):
        return [r["version"] for r in data_of(text)["postgresql"]["esr_table"]]

    def test_a_new_esr_row_is_added_in_order(self):
        _, text = docs()
        later = requirements.add_esr_row(text, "v12.4", True, date(2027, 2, 16), 15, "2027-11-11", "/x#v12-4")
        self.assertEqual(self.rows(later), ["v9.11", "v10.5", "v10.6", "v10.11", "v11.7", "v12.0", "v12.4"])
        between = requirements.add_esr_row(later, "v11.11", False, date(2026, 9, 16), 14, None, "/x#v11-11")
        self.assertEqual(self.rows(between), ["v9.11", "v10.5", "v10.6", "v10.11", "v11.7", "v11.11", "v12.0", "v12.4"])
        self.assertEqual(requirements.add_esr_row(between, "v12.4", True, date(2027, 2, 17), 16, None, "/y"), between)
        page, _ = docs()
        generated, _ = requirements.generate(page, data_of(between))
        self.assertLess(generated.index(">v11.11</a>"), generated.index(">v12.0</a>"))
        self.assertLess(generated.index(">v12.0</a>"), generated.index(">v12.4 ESR</a>"))

    def test_a_row_waiting_for_its_release_day_is_filled_later(self):
        _, text = docs()
        result = Result("release-docs", "v12.4.0")
        waiting = release_docs_pr.add_postgres_row(text, Version.parse("v12.4.0"), ESR, None, 15, result)
        self.assertIn('released: "TODO(release-agent): no Release Day for v12.4"', waiting)
        filled = release_docs_pr.add_postgres_row(waiting, Version.parse("v12.4.0"), ESR, date(2027, 2, 16), 15, result)
        self.assertIn("{version: v12.4, esr: true, released: 2027-02-16,", filled)
        self.assertEqual(self.rows(filled).count("v12.4"), 1)

    def test_pending_as_of_gets_the_release_and_its_day(self):
        _, text = docs()
        pending = text.replace('opensearch_minimum: "2"', 'opensearch_minimum: "3"').replace(
            "opensearch_minimum_as_of: {version: v12.0, released: 2026-10-16}", "opensearch_minimum_as_of: pending")
        filled, count = requirements.fill_as_of(pending, "v12.3", date(2027, 1, 15))
        self.assertEqual(count, 1)
        page, _ = docs()
        generated, _ = requirements.generate(page, data_of(filled))
        self.assertIn("As of Mattermost Server v12.3 (January 2027), OpenSearch v3.x is the minimum supported version; "
                      "OpenSearch v2.x is no longer a supported search backend.", generated)


class DriftTest(unittest.TestCase):
    def files(self, page=None, text=None):
        real_page, real_text = docs()
        return {requirements.PAGE: page or real_page, requirements.DATA: text or real_text}

    def test_no_drift_on_the_real_docs(self):
        check = cli.requirements_check(self.files(), 15, "master", TODAY, base_page=docs()[0])
        self.assertEqual((check.errors, check.pending, check.status), ([], [], "ok"))

    def test_postgres_drift_is_caught(self):
        check = cli.requirements_check(self.files(), 16, "release-12.2", TODAY, generated_from=docs()[1])
        self.assertEqual(check.status, "drift")
        self.assertIn("the server requires 16 (MinimumPostgresMajorVersion in server/public/model/config.go on "
                      "release-12.2) but docs/main/deployment-guide/software-requirements.yaml says 15", check.errors[0])
        missing = cli.requirements_check(self.files(), None, "master", TODAY, generated_from=docs()[1])
        self.assertIn("MinimumPostgresMajorVersion not found", missing.errors[0])

    def test_the_file_must_agree_with_its_esr_table(self):
        _, text = docs()
        raised = text.replace("postgresql:\n  minimum: 15", "postgresql:\n  minimum: 16")
        check = cli.requirements_check(self.files(text=raised), 16, "master", TODAY, generated_from=raised)
        self.assertTrue(any("its esr_table says 15" in e for e in check.errors), check.errors)
        shuffled = text.replace("v10.5, esr: true", "v10.55, esr: true")
        self.assertTrue(any("version order" in e for e in requirements.check_postgres(data_of(shuffled), 15, "m", TODAY)))

    def test_an_edit_inside_markers_fails_a_pr(self):
        page, _ = docs()
        edited = page.replace("<td>v156+</td>\n<td>v156+</td>\n</tr>\n<tr>\n<td>Firefox</td>",
                              "<td>v157+</td>\n<td>v156+</td>\n</tr>\n<tr>\n<td>Firefox</td>")
        self.assertNotEqual(edited, page)
        check = cli.requirements_check(self.files(page=edited), 15, "this branch", TODAY, base_page=page)
        self.assertEqual(check.errors, [f"PC web: edited by hand between the requirements markers. Change {requirements.DATA} instead"])

    def test_an_edit_outside_markers_is_fine(self):
        page, _ = docs()
        edited = page.replace("Email client", "Email clients")
        check = cli.requirements_check(self.files(page=edited), 15, "this branch", TODAY, base_page=page)
        self.assertEqual(check.errors, [])

    def test_a_pr_that_only_changes_the_file_is_pending(self):
        page, text = docs()
        dropped = text.replace("- Oracle Linux 9+\n", "")
        check = cli.requirements_check(self.files(text=dropped), 15, "this branch", TODAY, base_page=page)
        self.assertEqual(check.errors, [])
        self.assertEqual(check.pending, [f"Server operating system: {requirements.DATA} changed; the next release docs "
                                         "PR updates the page"])

    def test_the_release_docs_pr_must_match_the_file(self):
        _, text = docs()
        dropped = text.replace("- Oracle Linux 9+\n", "")
        check = cli.requirements_check(self.files(text=dropped), 15, "release-12.2", TODAY, release_docs=True)
        self.assertEqual(check.status, "drift")
        self.assertTrue(check.errors[0].startswith("Server operating system: the table doesn't match"))

    def test_on_master_a_hand_edit_fails_and_an_unpublished_change_is_pending(self):
        page, text = docs()
        dropped = text.replace("- Oracle Linux 9+\n", "")
        pending = cli.requirements_check(self.files(text=dropped), 15, "master", TODAY, generated_from=text)
        self.assertEqual((pending.errors, len(pending.pending)), ([], 1))
        edited = page.replace("PostgreSQL 15.0+{/*", "PostgreSQL 14.0+{/*")
        hand = cli.requirements_check(self.files(page=edited), 15, "master", TODAY, generated_from=text)
        self.assertEqual(hand.errors, [f"PostgreSQL minimum: edited by hand between the requirements markers. Change "
                                       f"{requirements.DATA} instead"])


class CheckCommandTest(unittest.TestCase):
    def run_check(self, files, env, gh):
        with tempfile.TemporaryDirectory() as root:
            for path, text in files.items():
                os.makedirs(os.path.dirname(os.path.join(root, path)), exist_ok=True)
                with open(os.path.join(root, path), "w", encoding="utf-8") as f:
                    f.write(text)
            out = io.StringIO()
            with redirect_stdout(out):
                code = cli.check_requirements({"REPO_ROOT": root, "NOW": TODAY.isoformat(), **env}, gh)
            return code, out.getvalue()

    def test_weekly_run_reports_ok_or_drift_first(self):
        page, text = docs()
        gh = FakeGitHub()
        gh.add_repo(cli.SERVER_REPO, {requirements.DATA: text})
        gh.path_commits[(cli.SERVER_REPO, requirements.PAGE)] = gh.branch_sha(cli.SERVER_REPO, "master")
        files = {requirements.PAGE: page, requirements.DATA: text, browsers.STRINGS: strings(),
                 requirements.POSTGRES_CODE: "\tMinimumPostgresMajorVersion = 15\n"}
        code, out = self.run_check(files, {"EVENT_NAME": "schedule"}, gh)
        self.assertEqual(code, 0)
        self.assertTrue(out.startswith("## Software requirements: ok\n"), out)
        code, out = self.run_check({**files, requirements.POSTGRES_CODE: "\tMinimumPostgresMajorVersion = 16\n"},
                                   {"EVENT_NAME": "schedule"}, gh)
        self.assertEqual(code, 1)
        self.assertTrue(out.startswith("## Software requirements: drift\n"), out)
        self.assertIn("::error title=Software requirements drift::PostgreSQL: the server requires 16", out)

    def test_the_release_docs_pr_reads_the_release_branch(self):
        page, text = docs()
        gh = FakeGitHub()
        gh.add_repo(cli.SERVER_REPO, {})
        gh.push(cli.SERVER_REPO, "master", {})
        gh.repos[cli.SERVER_REPO]["branches"]["release-12.2"] = [
            {"sha": "rel", "commit": {}, "files": {requirements.POSTGRES_CODE: "\tMinimumPostgresMajorVersion = 16\n"}}]
        files = {requirements.PAGE: page, requirements.DATA: text,
                 requirements.POSTGRES_CODE: "\tMinimumPostgresMajorVersion = 15\n"}
        code, out = self.run_check(files, {"EVENT_NAME": "pull_request", "HEAD_REF": "release-agent/v12.2.0/release-docs"}, gh)
        self.assertEqual(code, 1)
        self.assertIn("on release-12.2", out)


class ReleaseDocsStepTest(unittest.TestCase):
    def test_the_step_reads_the_file_from_the_base_branch(self):
        files = real_docs()
        newer = files[requirements.DATA].replace("- Oracle Linux 9+\n", "")
        days = {"Server": {(12, 1): date(2026, 11, 16), (12, 3): date(2027, 1, 15), (12, 4): date(2027, 2, 16)},
                "Mobile": {(2, 46): date(2026, 11, 16)}, "Desktop": {(6, 4): date(2026, 11, 16)}}
        built = release_docs_pr.build(Version.parse("v12.2.0"), files, ESR, date(2026, 12, 16), 15, days,
                                      requirements_data=newer, requirements_prs=["mattermost/mattermost#40600"])
        self.assertEqual(built.files[requirements.DATA], newer)
        self.assertIn("Red Hat Enterprise Linux 9+.{/* requirements:end */}", built.files[requirements.PAGE])
        self.assertIn("- Server operating system: Ubuntu 22.04+, Debian Bookworm+, CentOS Stream 9+, Red Hat Enterprise "
                      "Linux 9+, Oracle Linux 9+. → Ubuntu 22.04+, Debian Bookworm+, CentOS Stream 9+, Red Hat "
                      "Enterprise Linux 9+.", built.body)
        self.assertIn("Changes to the file since the page was last generated: mattermost/mattermost#40600", built.body)

    def test_prs_that_changed_the_file_since_the_page(self):
        gh = FakeGitHub()
        gh.path_history[(cli.SERVER_REPO, requirements.PAGE)] = [{"sha": "p1", "date": "2026-11-16T00:00:00Z"}]
        gh.path_history[(cli.SERVER_REPO, requirements.DATA)] = [{"sha": "d2", "date": "2026-11-20T00:00:00Z"},
                                                               {"sha": "p1", "date": "2026-11-16T00:00:00Z"}]
        gh.pulls_by_commit[(cli.SERVER_REPO, "d2")] = [{"number": 40600}]
        gh.pulls_by_commit[(cli.SERVER_REPO, "p1")] = [{"number": 40000}]
        self.assertEqual(cli.requirements_prs(gh, "master", Result("release-docs", "v12.2.0")), ["mattermost/mattermost#40600"])


if __name__ == "__main__":
    unittest.main()
