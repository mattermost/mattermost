"""Browser and mobile minimums: the rules, the proposals in the release docs PR, and the server strings."""

import json
import unittest
from datetime import date

from release_docs import __main__ as cli
from release_docs import browsers, publish, release_docs_pr, requirements
from release_docs.github import GitHubError
from release_docs.publish import Target
from release_docs.result import Result
from release_docs.versions import Version

from .fakes import FakeGitHub
from . import test_requirements
from .test_requirements import data_of, docs, strings
from .test_tasks import ESR, real_docs

DAY = date(2026, 12, 16)
DESKTOP_PAGE = real_docs()[release_docs_pr.DESKTOP_RELEASES]
FIREFOX = [{"cycle": "153", "lts": True, "eol": False}, {"cycle": "152", "lts": False, "eol": "2026-10-13"},
           {"cycle": "140", "lts": True, "eol": "2026-09-29"}, {"cycle": "128", "lts": True, "eol": "2025-09-16"},
           {"cycle": "115", "lts": True, "eol": "2027-03-31"}]
MACOS = [{"cycle": "27", "releaseDate": "2026-09-14"}, {"cycle": "26", "releaseDate": "2025-09-15"},
         {"cycle": "15", "releaseDate": "2024-09-16"}, {"cycle": "14", "releaseDate": "2023-09-26"}]
ELECTRON = [{"version": "41.2.0", "chrome": "146.0.7680.31"}, {"version": "47.0.1", "chrome": "160.0.8200.1"}]


def feeds(**overrides):
    """A fetch serving the public feeds; a feed set to None answers 503."""
    served = {browsers.FIREFOX_CYCLES: FIREFOX, browsers.MACOS_CYCLES: MACOS, browsers.ELECTRON_RELEASES: ELECTRON}
    served.update({getattr(browsers, k): v for k, v in overrides.items()})

    def fetch(url, method="GET"):
        if url not in served:
            raise AssertionError(f"unexpected fetch {url}")
        return (503, "") if served[url] is None else (200, json.dumps(served[url]))
    return fetch


def github(electron="41.2.0", ios_target="18.0", min_sdk=30):
    gh = FakeGitHub()
    gh.add_repo(browsers.DESKTOP_REPO, {"package.json": json.dumps({"devDependencies": {"electron": f"^{electron}"}})},
                default="v6.2.5")
    gh.add_repo(browsers.MOBILE_REPO, {
        browsers.IOS_PROPERTIES: json.dumps({"deploymentTarget": ios_target}) if ios_target else None,
        browsers.IOS_PODFILE: "app_deployment_target = podfile_properties['deploymentTarget'] || '17.0'\n",
        browsers.ANDROID_GRADLE: f"buildscript {{\n    ext {{\n        minSdkVersion = {min_sdk}\n"}, default="main")
    return gh


def findings(gh=None, fetch=None, day=DAY):
    return {f.name: f for f in browsers.findings(gh or github(), fetch or feeds(), DESKTOP_PAGE, data_of(docs()[1]), day)}


class RulesTest(unittest.TestCase):
    def test_chrome_and_edge_are_the_chromium_of_the_oldest_supported_desktop_app(self):
        found = findings()
        self.assertEqual((found["Chrome"].value, found["Edge"].value), ("146", "146"))
        self.assertEqual(found["Chrome"].why, "Chromium of Electron 41.2.0 in Desktop v6.2.5, the oldest Desktop app "
                                              "supported on 2026-12-16 (v6.2)")

    def test_firefox_is_the_esr_after_the_newest_ended_one_not_the_extended_115(self):
        self.assertEqual(browsers.firefox(feeds(), DAY), ("153", "Firefox ESR 153, the ESR after 140 (end of life 2026-09-29)"))
        self.assertEqual(browsers.firefox(feeds(), date(2026, 9, 1))[0], "140")

    def test_safari_is_the_newest_safari_for_the_minimum_macos(self):
        self.assertEqual(browsers.safari(feeds(), DAY, "macOS 15+")[0], "27")
        self.assertEqual(browsers.safari(feeds(), date(2026, 8, 1), "macOS 15+")[0], "26")
        self.assertEqual(browsers.safari(feeds(), DAY, "macOS 14+")[0], "26")
        self.assertEqual(browsers.safari_for(14), 17)

    def test_mobile_minimums_come_from_the_mobile_app(self):
        found = findings()
        self.assertEqual([found[n].value for n in ("iOS", "Android", "Mobile Safari")], ["18.0", "11", "18"])
        self.assertEqual(findings(github(ios_target=None))["iOS"].value, "17.0")
        unknown = findings(github(min_sdk=24))["Android"]
        self.assertEqual((unknown.value, unknown.why), (None, "Android API level 24 isn't one this rule knows"))

    def test_a_failed_fetch_says_couldnt_check(self):
        found = findings(fetch=feeds(ELECTRON_RELEASES=None))
        self.assertEqual((found["Chrome"].value, found["Edge"].value), (None, None))
        self.assertEqual(found["Chrome"].why, f"{browsers.ELECTRON_RELEASES} answered 503")
        self.assertEqual(found["Firefox"].value, "153")
        missing = findings(gh=FakeGitHub())
        self.assertIsNone(missing["Chrome"].value)
        self.assertEqual(missing["iOS"].why, f"{browsers.MOBILE_REPO} has no iOS deployment target")

    def test_github_failing_says_couldnt_check(self):
        class Down(FakeGitHub):
            def file(self, repo, path, ref):
                raise GitHubError(503, "unavailable")
        found = findings(gh=Down())
        self.assertEqual([found[n].value for n in ("Chrome", "iOS")], [None, None])
        self.assertEqual(found["Chrome"].why, "GitHubError reading the source")
        self.assertEqual(found["Firefox"].value, "153")

    def test_no_supported_desktop_app_says_so(self):
        found = findings(day=date(2028, 1, 1))["Chrome"]
        self.assertEqual(found.why, "no Desktop release on the Desktop releases page is supported on 2028-01-01")


class ProposalTest(unittest.TestCase):
    def propose(self, fetch=None, gh=None):
        _, text = docs()
        return requirements.propose(text, data_of(text), list(findings(gh or github(electron="47.0.1"), fetch).values()))

    def test_a_higher_minimum_is_an_unticked_line_and_a_change_to_the_file(self):
        _, text = docs()
        changed, lines, strings_ = self.propose()
        self.assertIn("- [ ] Chrome: 156 → 160 (Chromium of Electron 47.0.1 in Desktop v6.2.5, the oldest Desktop app "
                      "supported on 2026-12-16 (v6.2)) <!-- browser-minimum -->", lines)
        self.assertIn("- [ ] Edge: 156 → 160 (Chromium of Electron 47.0.1 in Desktop v6.2.5, the oldest Desktop app "
                      "supported on 2026-12-16 (v6.2)) <!-- browser-minimum -->", lines)
        self.assertIn("- Firefox: 153, no change (Firefox ESR 153, the ESR after 140 (end of life 2026-09-29)).", lines)
        self.assertEqual([b["self_hosted"] for b in data_of(changed)["browsers"]], [160, 153, 27, 160])
        self.assertEqual(changed.replace("160", "156"), text)
        self.assertEqual(strings_, ['`web.error.unsupported_browser.min_browser_version.chrome`: "Version 160+"',
                                    '`web.error.unsupported_browser.min_browser_version.edge`: "Version 160+"'])

    def test_a_lower_value_is_never_proposed(self):
        _, text = docs()
        changed, lines, _ = self.propose(gh=github(electron="41.2.0"))
        self.assertEqual(changed, text)
        self.assertIn("- Chrome: no change. The rule gives 146 (Chromium of Electron 41.2.0 in Desktop v6.2.5, the oldest "
                      "Desktop app supported on 2026-12-16 (v6.2)), below the file's 156; a minimum is never lowered by a "
                      "proposal.", lines)

    def test_a_failed_fetch_proposes_nothing(self):
        _, text = docs()
        changed, lines, strings_ = self.propose(fetch=feeds(ELECTRON_RELEASES=None, FIREFOX_CYCLES=None, MACOS_CYCLES=None),
                                                gh=FakeGitHub())
        self.assertEqual((changed, strings_), (text, []))
        self.assertIn(f"- Firefox: couldn't check ({browsers.FIREFOX_CYCLES} answered 503). Nothing proposed; the file keeps 153.",
                      lines)
        self.assertFalse([line for line in lines if line.startswith("- [ ]")])

    def test_a_row_with_an_inline_comment_is_still_found(self):
        _, text = docs()
        commented = text.replace("- browser: Chrome\n", "- browser: Chrome # desktop browser\n")
        changed, lines, _ = requirements.propose(commented, data_of(commented),
                                                 list(findings(github(electron="47.0.1")).values()))
        self.assertIn("- browser: Chrome # desktop browser\n    self_hosted: 160\n", changed)
        self.assertTrue(any(line.startswith("- [ ] Chrome: 156 → 160") for line in lines))

    def test_mobile_values_keep_their_quotes(self):
        changed, lines, _ = self.propose(gh=github(electron="41.2.0", ios_target="26.0", min_sdk=31))
        self.assertIn('  ios: "26.0"\n  android: "12"\n', changed)
        self.assertIn("  ios: \"26.0\"\n  safari: 26\n", changed)
        self.assertIn("- [ ] Mobile Safari: 18 → 26 (the mobile app's iOS deployment target 26.0 and Android "
                      "minSdkVersion 31) <!-- browser-minimum -->", lines)


class ReleaseDocsBodyTest(unittest.TestCase):
    def test_the_pr_lists_the_proposals_the_server_strings_and_the_sources(self):
        minimums = list(findings(github(electron="47.0.1")).values())
        built = release_docs_pr.build(Version.parse("v12.2.0"), real_docs(), ESR, DAY, 15, {}, minimums=lambda page: minimums)
        self.assertIn("chrome: 160", built.files[requirements.DATA].replace("self_hosted: 160", "chrome: 160"))
        self.assertIn("<td>Chrome</td>\n<td>v160+</td>\n<td>v160+</td>", built.files[requirements.PAGE])
        self.assertIn("- [ ] Chrome: 156 → 160", built.body)
        self.assertIn("After this PR merges, open a separate server PR setting these strings in `server/i18n/en.json` "
                      "(this PR doesn't change them):", built.body)
        self.assertIn('- `web.error.unsupported_browser.min_browser_version.edge`: "Version 160+"', built.body)
        self.assertIn(f"Sources: the Desktop releases page, `mattermost/desktop` package.json at that release's tag, "
                      f"{browsers.ELECTRON_RELEASES}, {browsers.FIREFOX_CYCLES}, {browsers.MACOS_CYCLES}", built.body)
        self.assertNotIn(browsers.STRINGS, built.files)

    def test_the_rules_read_the_desktop_page_after_a_late_release_extends_it(self):
        seen, files = [], real_docs()
        page = files[release_docs_pr.DESKTOP_RELEASES]
        files[release_docs_pr.DESKTOP_RELEASES] = page.replace("Support Ends: 2027-05-15", "Support Ends: 2026-12-01")
        release_docs_pr.build(Version.parse("v12.2.0"), files, ESR, DAY, 15, {"Desktop": {(6, 4): date(2026, 12, 20)}},
                              minimums=lambda page: seen.append(page) or [])
        self.assertIn("Support Ends: 2026-12-19", seen[0])
        self.assertEqual(browsers.oldest_desktop(seen[0], DAY)[0], "v6.3")

    def test_without_minimums_the_body_has_no_proposals(self):
        built = release_docs_pr.build(Version.parse("v12.2.0"), real_docs(), ESR, DAY, 15, {})
        self.assertNotIn("Browser and mobile minimums", built.body)

    def test_the_task_computes_them_and_a_dead_network_proposes_nothing(self):
        gh = github()
        gh.add_repo(cli.SERVER_REPO, {**real_docs(), release_docs_pr.POSTGRES_REQUIREMENT: "\tMinimumPostgresMajorVersion = 15\n"})
        gh.milestone_list[cli.SERVER_REPO] = [{"title": "v12.1.0", "due_on": "2026-11-13T08:00:00Z"}]
        env = {"EVENT_NAME": "workflow_dispatch", "ESR_VERSIONS": ESR, "MODE": "dry_run", "NOW": "2026-10-28"}
        run = cli.run_task("release-docs", "v12.1.0", env, gh, None, fetch=lambda url, method="GET": (0, ""))
        self.assertIn(f"- Firefox: couldn't check ({browsers.FIREFOX_CYCLES} answered no response). Nothing proposed",
                      run.result.body)
        self.assertNotIn("<!-- browser-minimum -->", run.result.body)


class StringsDriftTest(unittest.TestCase):
    def files(self, text=None, en_json=None):
        page, real = docs()
        return {requirements.PAGE: page, requirements.DATA: text or real, browsers.STRINGS: en_json or strings()}

    def test_matching_strings_pass(self):
        check = cli.requirements_check(self.files(), 15, "master", DAY, base_page=docs()[0])
        self.assertEqual((check.errors, check.pending), ([], []))

    def test_a_string_that_differs_from_the_file_is_drift(self):
        check = cli.requirements_check(self.files(en_json=strings(firefox=140)), 15, "master", DAY, base_page=docs()[0])
        self.assertEqual(check.errors, [
            "Server strings: `web.error.unsupported_browser.min_browser_version.firefox` in server/i18n/en.json says "
            f"'Version 140+', but {requirements.DATA} says Firefox 153. Change them together"])
        unreadable = cli.requirements_check(self.files(en_json="{"), 15, "master", DAY, base_page=docs()[0])
        self.assertEqual(unreadable.errors, ["Server strings: server/i18n/en.json couldn't be read"])

    def test_in_the_release_docs_pr_a_raised_browser_waits_for_the_server_pr(self):
        page, real = docs()
        raised = real.replace("self_hosted: 156\n    cloud: 156\n  - browser: Firefox", "self_hosted: 160\n    cloud: 160\n  - browser: Firefox")
        generated, _ = requirements.generate(page, data_of(raised))
        files = {**self.files(text=raised), requirements.PAGE: generated}
        body = "- [x] Chrome: 156 → 160 (…) <!-- browser-minimum -->"
        check = cli.requirements_check(files, 15, "release-12.2", DAY, release_docs=True, body=body, base_data=real)
        self.assertEqual(check.errors, [])
        self.assertEqual(len(check.pending), 1)
        self.assertIn("The server PR listed in this PR's description changes it after this PR merges", check.pending[0])
        on_master = cli.requirements_check(files, 15, "master", DAY, generated_from=raised)
        self.assertTrue(on_master.errors[0].startswith("Server strings: `web.error.unsupported_browser.min_browser_version.chrome`"))

    def test_an_unticked_proposal_fails_the_release_docs_pr(self):
        body = "- [ ] Firefox: 153 → 160 (…) <!-- browser-minimum -->\n- [ ] something else\n- [x] Chrome: 150 → 156 <!-- browser-minimum -->"
        check = cli.requirements_check(self.files(), 15, "release-12.2", DAY, release_docs=True, body=body, base_data=docs()[1])
        self.assertEqual(check.errors, [f"Browser minimum proposal not approved: Firefox: 153 → 160 (…). Tick it in the PR "
                                        f"description, or remove its change from {requirements.DATA} and the line"])
        self.assertEqual(requirements.unticked_proposals(body), ["Firefox: 153 → 160 (…)"])

    def test_a_tick_for_a_value_the_file_no_longer_sets_fails(self):
        body = "- [x] Chrome: 150 → 160 (…) <!-- browser-minimum -->\n- [x] Firefox: 140 → 153 (…) <!-- browser-minimum -->"
        check = cli.requirements_check(self.files(), 15, "release-12.2", DAY, release_docs=True, body=body, base_data=docs()[1])
        self.assertEqual(check.errors, [
            f"Browser minimum proposal approved for a value the file no longer sets: Chrome → 160 ({requirements.DATA} "
            "says 156). The next run of the release docs PR proposes the file's value again"])

    def test_a_raised_browser_with_two_different_minimums_is_drift(self):
        page, real = docs()
        split = real.replace("self_hosted: 156\n    cloud: 156\n  - browser: Firefox", "self_hosted: 160\n    cloud: 156\n  - browser: Firefox")
        files = {**self.files(text=split), requirements.PAGE: requirements.generate(page, data_of(split))[0]}
        check = cli.requirements_check(files, 15, "release-12.2", DAY, release_docs=True, body="", base_data=real)
        self.assertEqual(check.pending, [])
        self.assertTrue(check.errors[0].endswith("says Chrome 156 / 160. Change them together"))


class CheckCommandStringsTest(unittest.TestCase):
    def test_the_release_docs_pr_reads_its_description_and_the_file_on_master(self):
        page, text = docs()
        gh = FakeGitHub()
        gh.add_repo(cli.SERVER_REPO, {requirements.DATA: text})
        gh.pulls[cli.SERVER_REPO] = [{"number": 41000, "head": "release-agent/v12.2.0/release-docs", "state": "open",
                                      "body": "- [ ] Safari: 27 → 28 (…) <!-- browser-minimum -->"}]
        files = {requirements.PAGE: page, requirements.DATA: text, browsers.STRINGS: strings(),
                 requirements.POSTGRES_CODE: "\tMinimumPostgresMajorVersion = 15\n"}
        code, out = test_requirements.CheckCommandTest.run_check(self, files, {"EVENT_NAME": "pull_request", "HEAD_REF": "release-agent/v12.2.0/release-docs"}, gh)
        self.assertEqual(code, 1)
        self.assertIn("::error title=Software requirements drift::Browser minimum proposal not approved: Safari: 27 → 28", out)


class TicksTest(unittest.TestCase):
    def test_a_ticked_proposal_stays_ticked_when_the_body_is_rewritten(self):
        old = "intro\n- [x] Chrome: 156 → 160 (a) <!-- browser-minimum -->\n- [x] UI & Accessibility changelog.\n"
        new = ("intro\n- [ ] Chrome: 156 → 160 (a) <!-- browser-minimum -->\n- [ ] Edge: 156 → 160 (a) <!-- browser-minimum -->\n"
               "- [ ] UI & Accessibility changelog.\n")
        self.assertEqual(publish.kept_ticks(old, new),
                         "intro\n- [x] Chrome: 156 → 160 (a) <!-- browser-minimum -->\n- [ ] Edge: 156 → 160 (a) <!-- browser-minimum -->\n"
                         "- [ ] UI & Accessibility changelog.\n")
        changed = new.replace("160", "161")
        self.assertEqual(publish.kept_ticks(old, changed), changed)


class DescriptionRetryTest(unittest.TestCase):
    def target(self, body):
        gh = FakeGitHub()
        pr = {"number": 41000, "head": "release-agent/v12.2.0/release-docs", "state": "open", "body": body}
        gh.pulls[cli.SERVER_REPO] = [pr]
        return gh, Target(repo=cli.SERVER_REPO, base="master", branch=pr["head"], ref=pr["head"], sha="abc", pr=pr)

    def result(self, proposals):
        result = Result(release_docs_pr.TASK, "v12.2.0", repo=cli.SERVER_REPO)
        result.title, result.body = "Release docs for v12.2", "\n".join(["Release docs", *proposals])
        return result

    def test_committed_files_with_a_stale_description_update_the_description_only(self):
        line = "- [ ] Chrome: 156 → 160 (…) <!-- browser-minimum -->"
        gh, target = self.target("old description <!-- release-automation:confirmed-breaking -->")
        outcome = publish.apply(gh, self.result([line]), target, live=True)
        self.assertEqual(outcome, "Updated PR #41000's description (the browser minimum proposals); its files were "
                                  "already up to date.")
        self.assertEqual([w[0] for w in gh.writes], ["update_pr"])
        body = gh.pulls[cli.SERVER_REPO][0]["body"]
        self.assertIn(line, body)
        self.assertIn("<!-- release-automation:confirmed-breaking -->", body)
        gh2, target2 = self.target(body.replace("- [ ] Chrome", "- [x] Chrome"))
        self.assertEqual(publish.apply(gh2, self.result([line]), target2, live=True), "PR #41000 is already up to date.")


if __name__ == "__main__":
    unittest.main()
