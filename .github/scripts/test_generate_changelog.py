#!/usr/bin/env python3
"""Regression tests for changelog merge, attribution, and bullet normalization."""

import os
import sys
import unittest
from pathlib import Path

os.environ.setdefault("GITHUB_TOKEN", "test")
os.environ.setdefault("REPOS", "mattermost/mattermost")
os.environ.setdefault("MILESTONE", "v11.12.0")
os.environ.setdefault("VERSION", "v11.12.0")

sys.path.insert(0, str(Path(__file__).resolve().parent))
import generate_changelog as gc  # noqa: E402


V11_STYLE = """## Release v11.11 - [Feature Release](https://example.com) \\{#release-v11-11-feature-release}

### Upgrade Impact

#### config.json
New setting options were added to ``config.json``.
 - **Changes to Enterprise Advanced plan:**
   - Under ``AccessControlSettings`` in ``config.json``, added ``ExistingSetting``.
 - Removed ``LdapSettings.LoginButtonColor`` configuration setting from the database.

<Important>

If you upgrade from a release earlier than v11.10, read the upgrade notes.

</Important>

### Improvements
See [this blog post](https://example.com) on the highlights in our latest release.

#### User Interface
 - Existing interface item.

### Bug Fixes
 - Fixed an issue where the sidebar kept its old state.
"""

TWO_SPACE = """## Release v11.9 - [Feature Release](https://example.com) \\{#release-v11-9-feature-release}

### Upgrade Impact

#### config.json
New setting options were added to ``config.json``.
  - **Changes to All plans:**
    - Under ``AccessControlSettings`` in ``config.json``, added ``ExistingSetting``.
  - Removed ``LdapSettings.LoginButtonColor`` configuration setting from the database.

<Important>

If you upgrade from a release earlier than v11.8, read the upgrade notes.

</Important>

### Improvements
See [this blog post](https://example.com) on the highlights in our latest release.
"""

FRAGMENT = """### Upgrade Impact
#### config.json
 - **Changes to Enterprise Advanced plan:**
   - Under ``AccessControlSettings`` in ``config.json``, added ``BrandNewSetting``.
 - **Changes to Professional plan:**
   - Under ``ServiceSettings`` in ``config.json``, added ``AnotherSetting``.
 - Removed ``TeamSettings.OldSetting`` configuration setting from the database.

#### Compatibility
 - Updated minimum Firefox version to 140.

### Bug Fixes
 - Fixed an issue where the sidebar failed to refresh.
"""


def _between(text: str, start: str, end: str) -> str:
    return text[text.find(start):text.find(end)]


class MergePlacementTest(unittest.TestCase):
    def test_new_config_bullets_stay_above_important(self):
        merged = gc.merge_into_entry(V11_STYLE, "v11.11", FRAGMENT)
        config = _between(merged, "#### config.json", "### Improvements")

        self.assertLess(config.find("BrandNewSetting"), config.find("<Important>"))
        self.assertLess(config.find("AnotherSetting"), config.find("<Important>"))
        self.assertLess(config.find("TeamSettings.OldSetting"), config.find("<Important>"))
        self.assertLess(config.find("#### Compatibility"), config.find("<Important>"))
        self.assertLess(merged.find("</Important>"), merged.find("### Improvements"))
        self.assertEqual(config.count("**Changes to Enterprise Advanced plan:**"), 1)
        self.assertIn("ExistingSetting", config)
        self.assertIn("sidebar failed to refresh", merged)
        self.assertIn("sidebar kept its old state", merged)

    def test_two_space_plan_label_is_reused(self):
        fragment = """### Upgrade Impact
#### config.json
 - **Changes to All plans:**
   - Under ``FileSettings`` in ``config.json``, added ``NewTwoSpaceTest``.
 - Removed ``ServiceSettings.Gone`` configuration setting from the database.
"""
        merged = gc.merge_into_entry(TWO_SPACE, "v11.9", fragment)
        config = _between(merged, "#### config.json", "### Improvements")

        self.assertEqual(config.count("**Changes to All plans:**"), 1)
        label = config.find("**Changes to All plans:**")
        setting = config.find("NewTwoSpaceTest")
        removed = config.find("ServiceSettings.Gone")
        important = config.find("<Important>")
        self.assertTrue(label < setting < important)
        self.assertTrue(label < removed < important)
        # The existing label line is unchanged, including its two-space indent.
        self.assertIn("  - **Changes to All plans:**", merged)
        setting_line = next(line for line in merged.split("\n") if "NewTwoSpaceTest" in line)
        label_line = next(line for line in merged.split("\n") if "**Changes to All plans:**" in line)
        self.assertGreater(gc._bullet_indent(setting_line), gc._bullet_indent(label_line))

    def test_schema_change_nests_under_summary_and_flattens_a_flat_list(self):
        nested = """## Release v11.11 - x

### Upgrade Impact
#### Database Schema Changes
 - The following schema changes are included in the v11.11 release.
   - Added a ``Foo`` column.

### Bug Fixes
 - Kept.
"""
        fragment = """### Upgrade Impact
#### Database Schema Changes
 - The following schema changes are included in the v11.11 release. No database downtime is expected.
   - Added a ``NewTable`` table.
"""
        merged = gc.merge_into_entry(nested, "v11.11", fragment)
        self.assertEqual(merged.count("The following schema changes"), 1)
        self.assertLess(merged.find("Foo"), merged.find("NewTable"))
        self.assertLess(merged.find("NewTable"), merged.find("### Bug Fixes"))

        flat = """## Release v12.0 - x

### Upgrade Impact
#### Database Schema Changes
 - Added a ``Foo`` column.
 - Added a ``Bar`` index.
"""
        merged = gc.merge_into_entry(flat, "v12.0", fragment.replace("v11.11", "v12.0"))
        self.assertNotIn("The following schema changes", merged)
        self.assertLess(merged.find("Bar"), merged.find("NewTable"))


class FragmentMergedTest(unittest.TestCase):
    def test_schema_summary_folded_into_a_reworded_one_is_not_lost(self):
        entry = """## Release v12.1 - x

### Upgrade Impact
#### Database Schema Changes
 - A reviewer reworded this summary of the v12.1 schema changes.
   - Added a ``Foo`` column.

### Bug Fixes
 - Kept.
"""
        fragment = """### Upgrade Impact
#### Database Schema Changes
 - The following schema changes are included in the v12.1 release. No database downtime is expected.
   - Added the ``healthfindings`` table.
"""
        merged = gc.merge_into_entry(entry, "v12.1", fragment)
        self.assertNotIn("The following schema changes", merged)
        self.assertIn("healthfindings", merged)
        gc.require_fragment_merged(fragment, merged)

        with self.assertRaises(RuntimeError):
            gc.require_fragment_merged(fragment, entry)


class BulletMarkerTest(unittest.TestCase):
    def test_empty_headings_are_dropped(self):
        raw = ("### Upgrade Impact\n\n#### Database Schema Changes\n\n#### config.json\n - Added a setting.\n\n"
               "### Removed and Deprecated Features\n#### Deprecated\n\n"
               "### Improvements\nSee BLOG_POST_LINK on the highlights.\n#### User Interface\n - Added a page.\n"
               "#### Performance\n\n### Go Version\n")
        self.assertEqual(gc.normalize_formatting(raw),
                         "### Upgrade Impact\n\n#### config.json\n - Added a setting.\n\n"
                         "### Improvements\nSee BLOG_POST_LINK on the highlights.\n#### User Interface\n - Added a page.\n"
                         "### Go Version\n")

    def test_star_and_plus_bullets_become_dashes_and_are_inserted(self):
        normalized = gc.normalize_formatting("* Fixed an issue where the toast never dismissed.\n  * Nested detail.\n+ Added a setting.\n")
        self.assertNotIn("\n* ", "\n" + normalized)
        self.assertNotIn("+ ", normalized)
        self.assertIn(" - Fixed an issue where the toast never dismissed.", normalized)
        self.assertIn("   - Nested detail.", normalized)

        entry = """## Release v11.12 - x

### Bug Fixes
 - Kept.
"""
        merged = gc.merge_into_entry(entry, "v11.12", "### Bug Fixes\n" + normalized)
        self.assertIn("toast never dismissed", merged)
        self.assertIn("Nested detail", merged)
        self.assertIn("Added a setting", merged)
        self.assertNotRegex(merged, r"^\* ", "star bullets must not survive into the entry")


class AttributionTest(unittest.TestCase):
    def test_multiline_raw_note_keeps_its_marker(self):
        raw = gc._raw_bullets([{
            "id": "N1",
            "text": "Fixed deeplink routing\nfor mobile clients",
        }])
        cleaned, items, referenced = gc.extract_source_markers(
            gc.escape_mdx_unsafe(gc.normalize_formatting(raw)),
            {"N1": "mattermost/mattermost#1"},
        )
        self.assertEqual(referenced, {"N1"})
        self.assertNotIn("[[N1]]", cleaned)
        self.assertIn("for mobile clients", cleaned)
        self.assertEqual(items[0]["sources"], ["mattermost/mattermost#1"])

    def test_several_markers_on_one_bullet_attribute_it_to_each_note(self):
        sources = {"N1": "mattermost/mattermost#1", "N2": "mattermost/mattermost#2", "N3": "mattermost/mattermost#3"}
        text = "### Bug Fixes\n - Fixed two related issues. [[N1]][[N2]]\n - Fixed another. [[N3, N3]]\n"
        cleaned, items, referenced = gc.extract_source_markers(text, sources)
        self.assertEqual(referenced, {"N1", "N2", "N3"})
        self.assertNotIn("[[", cleaned)
        self.assertEqual(len(items), 2)
        self.assertEqual(items[0]["sources"], ["mattermost/mattermost#1", "mattermost/mattermost#2"])

    def test_dropped_note_is_listed_and_its_pr_is_not_recorded(self):
        notes = [{"id": "N1", "source": "mattermost/mattermost#1", "text": "a"},
                 {"id": "N2", "source": "mattermost/mattermost#2", "text": "b"}]
        sources = {n["id"]: n["source"] for n in notes}
        self.assertEqual([n["id"] for n in gc.dropped_notes(notes, {"N1"})], ["N2"])
        self.assertEqual(gc.unattributed_sources(sources, {"N1"}), ["mattermost/mattermost#2"])
        self.assertEqual(gc._sources_of(sources, {"N1"}), {"mattermost/mattermost#1"})

    def test_a_recorded_pr_with_no_bullet_refuses_the_run(self):
        items = [{"sources": ["mattermost/mattermost#1"]}]
        gc.require_recorded_sources_placed({"mattermost/mattermost#1"}, items)
        with self.assertRaises(RuntimeError) as caught:
            gc.require_recorded_sources_placed({"mattermost/mattermost#1", "mattermost/mattermost#2"}, items)
        self.assertIn("mattermost/mattermost#2", str(caught.exception))

    def test_not_placed_block_is_rebuilt_each_run_and_removed_when_empty(self):
        dropped = [{"source": "mattermost/mattermost#2", "text": "Fixed `x`\nlater"}]
        body = gc.render_not_placed("Body\n", dropped)
        self.assertIn("- [ ] `mattermost/mattermost#2`: Fixed 'x' later", body)
        again = gc.render_not_placed(body, dropped)
        self.assertEqual(again.count("<!-- changelog-not-placed -->"), 1)
        self.assertEqual(again.count("Fixed 'x' later"), 1)
        # PR #2 isn't recorded, so the next run sends its note again: nothing to carry over.
        self.assertNotIn("not-placed", gc.render_not_placed(body, []))

    def test_a_recorded_prs_unplaced_note_stays_listed_until_ticked(self):
        # PR #1's other note was placed, so it's recorded and never sent again: the list is the
        # only place its dropped note is remembered.
        dropped = [{"source": "mattermost/mattermost#1", "text": "Second note of PR 1."}]
        recorded = {"mattermost/mattermost#1"}
        body = gc.render_not_placed("Body\n", dropped, recorded)
        kept = gc.render_not_placed(body, [], recorded)
        self.assertIn("- [ ] `mattermost/mattermost#1`: Second note of PR 1.", kept)
        ticked = kept.replace("- [ ] `mattermost/mattermost#1`", "- [x] `mattermost/mattermost#1`")
        self.assertNotIn("not-placed", gc.render_not_placed(ticked, [], recorded))
        # PR #2's note was listed while #2 wasn't recorded; this run sent it again and placed
        # it, so #2 is now recorded: the stale item must not be carried over.
        placed_later = gc.render_not_placed("Body\n", [{"source": "mattermost/mattermost#2", "text": "Fixed x."}])
        self.assertNotIn("not-placed", gc.render_not_placed(placed_later, [], {"mattermost/mattermost#2"},
                                                            {"mattermost/mattermost#2"}))
        # A list written before the checkboxes is carried over too.
        old = body.replace("- [ ] `", "- `")
        self.assertIn("- [ ] `mattermost/mattermost#1`: Second note of PR 1.", gc.render_not_placed(old, [], recorded))


NOTE_BODY = "#### Summary\nx\n\n#### Release Note\n```release-note\nAdded a thing.\n```\n"
NONE_BODY = "#### Summary\nx\n\n#### Release Note\n<!-- Write NONE if not needed -->\n```release-note\nNONE\n```\n"
EMPTY_TEMPLATE_BODY = "#### Summary\nx\n\n#### Release Note\n<!-- Write NONE if no release note is needed -->\n```release-note\n\n```\n"


class ReleaseNoteFlagTest(unittest.TestCase):
    def test_status(self):
        self.assertEqual(gc.release_note_status(NOTE_BODY), "notes")
        self.assertEqual(gc.release_note_status(NONE_BODY), "none")
        self.assertEqual(gc.release_note_status(EMPTY_TEMPLATE_BODY), "missing")
        self.assertEqual(gc.release_note_status("Just a summary."), "missing")
        self.assertEqual(gc.release_note_status(""), "missing")

    def test_flags(self):
        self.assertIsNone(gc.flag_reason("notes", {"release-note"}))
        self.assertIsNone(gc.flag_reason("none", set()))
        self.assertIsNone(gc.flag_reason("missing", {"release-note-none"}))
        self.assertIn("no release-note-none label", gc.flag_reason("missing", set()))
        self.assertIn("labelled release-note", gc.flag_reason("none", {"release-note"}))
        self.assertIsNone(gc.flag_reason("missing", {"release-note", "Changelog/Not Needed"}))

    def test_extraction_rules(self):
        template = (
            "#### Release Note\n<!--\n```release-note\nNONE\n```\n```release-note\n"
            "Example note.\n```\n-->\n"
        )
        self.assertIsNone(gc.extract_release_notes(template))
        self.assertEqual(gc.release_note_status(template), "missing")
        spinwick = NOTE_BODY + "\nSpinwick creation command:\n```\n/spinwick create\n```\n"
        self.assertEqual(gc.extract_release_notes(spinwick), ["Added a thing."])
        self.assertIsNone(gc.extract_release_notes("#### Release Note\n```\nATTACHMENTS_OMITTED.txt\n```\n"))
        self.assertEqual(gc.extract_release_notes("Summary.\n\n```release-note\nAdded a thing.\n```"), ["Added a thing."])
        self.assertEqual(gc.extract_release_notes("## Release Notes\n```release-note\nAdded a thing.\n```"), ["Added a thing."])
        for empty in ("NONE", "N/A", "---", ""):
            self.assertIsNone(gc.extract_release_notes(f"```release-note\n{empty}\n```"))
        self.assertEqual(gc.release_note_status("```release-note\nN/A\n```"), "none")
        self.assertEqual(gc.release_note_status("#### Release Note\nNONE\n"), "none")

    def test_note_quality(self):
        self.assertEqual(
            gc.note_quality_issue("Added ``AuditEventPostDelivered`` audit log event.\n🆕 New API file: `x_test.go`"),
            "machine-generated content",
        )
        self.assertEqual(
            gc.note_quality_issue("Added `DELETE /` (`deletePropertyFieldOptions`) API endpoint.\nAdded `GET /` (`getFoo`) API endpoint."),
            "an API endpoint with no path",
        )
        self.assertEqual(gc.note_quality_issue("Removed `` ``(`getFoo`) API endpoint."), "an API endpoint with no path")
        self.assertIsNone(gc.note_quality_issue("Added `DELETE /properties/groups/{group_name}/fields` (`deleteFields`) API endpoint."))
        self.assertEqual(gc.note_quality_issue("MM-12345"), "a bare ticket reference")
        self.assertEqual(gc.note_quality_issue("Fixes #38201."), "a bare ticket reference")
        self.assertEqual(gc.note_quality_issue("Enable Concurrent React features"), "under 6 words")
        self.assertIsNone(gc.note_quality_issue("Pre-packaged Jira plugin version [v5.0.0](https://example.com)."))
        self.assertIsNone(gc.note_quality_issue("Added ``fflate``."))
        self.assertIsNone(gc.note_quality_issue("Fixed an issue where the sidebar kept its old state."))

    def test_owner_of_a_bot_pr_is_its_assignee(self):
        self.assertEqual(gc.pr_owner({"user": {"login": "dev", "type": "User"}}), "dev")
        bot = {"user": {"login": "cursor[bot]", "type": "Bot"}, "assignees": [{"login": "hanzei"}]}
        self.assertEqual(gc.pr_owner(bot), "hanzei")
        self.assertIsNone(gc.pr_owner({"user": {"login": "unified-ci-app[bot]", "type": "Bot"}, "assignees": []}))
        self.assertEqual(
            gc.missing_by_owner([{"source": "a#1", "owner": None}, {"source": "a#2", "owner": "x"},
                                 {"source": "a#3", "owner": "y"}, {"source": "a#4", "owner": "y"}]),
            [{"owner": "y", "sources": ["a#3", "a#4"]}, {"owner": "x", "sources": ["a#2"]},
             {"owner": None, "sources": ["a#1"]}],
        )

    def test_gap_status_tells_unchecked_from_unchanged(self):
        derived = [{"source": "websocket:x@added"}, {"source": "websocket:y@removed"}, {"source": "migration:000230_x"}]
        gaps = {g["section"]: g for g in gc.gap_status(derived, True, "go1.26.10", "branch", "v1.26.10")}
        self.assertEqual(gaps["WebSocket events"]["detail"], "1 added, 1 removed")
        self.assertEqual(gaps["Database schema changes"]["status"], "ready")
        self.assertEqual(gaps["Pre-packaged plugins"]["status"], "no_changes_this_release")
        self.assertIn("unchanged from the previous entry", gaps["Go version"]["detail"])
        self.assertTrue(gaps["Benchmarking"]["blocks_publish"])
        unchecked = {g["section"]: g["status"] for g in gc.gap_status([], False, "", None, None)}
        self.assertEqual(set(unchecked.values()), {"not_yet_checked"})

    def test_docs_line_is_split_from_the_note(self):
        site = "https://docs.mattermost.com"
        self.assertEqual(gc.split_docs_line("Added a thing.\nDocs: https://docs.mattermost.com/a/b#c"),
                         ("Added a thing.", f"{site}/a/b#c"))
        self.assertEqual(gc.split_docs_line("Added a thing.\n  docs: /a/b  "), ("Added a thing.", f"{site}/a/b"))
        self.assertEqual(gc.split_docs_line("Added a thing.\nDocs: [page](https://docs.mattermost.com/a)"),
                         ("Added a thing.", f"{site}/a"))
        self.assertEqual(gc.split_docs_line("Added a thing.\nDocs: N/A"), ("Added a thing.", None))
        self.assertEqual(gc.split_docs_line("Added a thing."), ("Added a thing.", None))

    def test_private_repo_links_say_so(self):
        private = ["mattermost/enterprise"]
        self.assertEqual(gc._pr_link("mattermost/enterprise#7", private),
                         "[mattermost/enterprise#7](https://github.com/mattermost/enterprise/pull/7) (private repo)")
        self.assertEqual(gc._pr_link("mattermost/mattermost#7", private),
                         "[mattermost/mattermost#7](https://github.com/mattermost/mattermost/pull/7)")
        self.assertEqual(gc._pr_link("plugin:mattermost-plugin-calls@v1.12.6", private), "`plugin:mattermost-plugin-calls@v1.12.6`")

    def test_cherry_pick_origin(self):
        self.assertEqual(gc.cherry_picked_from("Automated cherry pick of #39121"), 39121)
        self.assertEqual(gc.cherry_picked_from("Cherry pick #38833 to release-12.1"), 38833)
        self.assertEqual(gc.cherry_picked_from("Bumping prepackaged Dataminr plugin version to v3.0.0 (#39291)"), 39291)
        self.assertIsNone(gc.cherry_picked_from("Fix #123 in the sidebar"))


class SeedTest(unittest.TestCase):
    def test_seed_includes_prs_merged_before_the_pr_was_opened_and_derived_notes(self):
        notes = [
            {"source": "mattermost/mattermost#1", "merged_at": "2026-10-19T10:00:00Z"},
            {"source": "mattermost/mattermost#2", "merged_at": "2026-10-21T10:00:00Z"},
            {"source": "mattermost/mattermost#3", "merged_at": None},
            {"source": "plugin:mattermost-plugin-calls@v1.12.6", "derived": True},
        ]
        self.assertEqual(
            gc.seed_sources(notes, "2026-10-20T05:50:50Z"),
            {"mattermost/mattermost#1", "plugin:mattermost-plugin-calls@v1.12.6"},
        )


ENTRY_V12_1 = """## Release v12.1 - [Feature Release](https://docs.mattermost.com/product-overview/release-policy.html#release-types) \\{#release-v12-1-feature-release}

**Release day: 2026-11-13**

### Improvements
See [this blog post](https://example.com) on the highlights in our latest release.

#### User Interface
 - A reviewer rewrote this bullet completely.

### Bug Fixes
 - Fixed an issue that was already here.

### Go Version
 - v12.1 is built with Go ``v1.27.1``.
"""


class MainTest(unittest.TestCase):
    """main() end to end, with the GitHub API and git stubbed."""

    def setUp(self):
        import tempfile
        self.tmp = Path(tempfile.mkdtemp())
        self.changelog = self.tmp / "mattermost-v12-changelog.mdx"
        self.out = self.tmp / "out"
        self.saved = {
            name: getattr(gc, name)
            for name in ("get_milestone_number", "repo_is_private", "docs_site", "get_merged_prs", "get_pr_details", "polish_with_ai", "place_missing_with_ai", "VERSION", "MILESTONE_TITLE", "REPOS")
        }
        self.saved_derived = gc.changelog_release.derived_notes
        self.saved_show = gc.changelog_release.git_show
        self.saved_benchmark = gc.changelog_release.benchmark_notes
        gc.changelog_release.benchmark_notes = lambda version: []
        self.saved_cut = gc.release_branch_cut
        gc.release_branch_cut = lambda ref: "2026-10-16T09:18:58Z"
        self.merged_since = {}
        self.saved_merged = gc.merged_prs_since
        gc.merged_prs_since = lambda repo, since: self.merged_since
        self.saved_env = dict(os.environ)
        gc.VERSION = gc.MILESTONE_TITLE = "v12.1.0"
        gc.REPOS = ["mattermost/mattermost"]
        gc.get_milestone_number = lambda repo, title: 7
        gc.repo_is_private = lambda repo: repo == "mattermost/enterprise"
        self.site_pages = {"docs/main/product-overview/release-policy.mdx": "## Release types\n"}
        gc.docs_site = lambda ref: gc.changelog_release.DocsSite(list(self.site_pages), self.site_pages.get)
        gc.get_merged_prs = lambda repo, number: self.prs
        self.details = {}
        gc.get_pr_details = lambda repo, number: self.details.get(number, {"head_ref": f"branch-{number}", "files": []})
        gc.changelog_release.derived_notes = lambda base, head: [
            {"source": "plugin:mattermost-plugin-calls@v1.12.6", "derived": True,
             "text": "Pre-packaged Calls plugin version [v1.12.6](https://example.com).",
             "fallback": "Pre-packaged Calls plugin version [v1.12.6](https://example.com)."},
        ] if base else []
        gc.changelog_release.git_show = lambda ref, path: "FROM golang:1.27.1-bookworm\n"
        os.environ.pop("ANTHROPIC_API_KEY", None)
        os.environ.update({
            "CHANGELOG_PATH": str(self.changelog), "OUTPUT_DIR": str(self.out),
            "RELEASE_DATE": "2026-11-13", "RELEASE_HEAD_REF": "origin/release-12.1",
            "RELEASE_BASE_REF": "v12.0.0", "GITHUB_OUTPUT": str(self.tmp / "gh_output"),
        })
        self.prs = [
            self._pr(1, NOTE_BODY.replace("Added a thing.", "Added the first thing."), "2026-10-19T10:00:00Z"),
            self._pr(2, NOTE_BODY.replace("Added a thing.", "Fixed an issue found later."), "2026-10-21T10:00:00Z"),
            self._pr(3, NONE_BODY, "2026-10-19T11:00:00Z", ["release-note-none"]),
            self._pr(4, EMPTY_TEMPLATE_BODY, "2026-10-19T12:00:00Z"),
            self._pr(5, EMPTY_TEMPLATE_BODY, "2026-10-19T13:00:00Z", ["release-note"]),
        ]
        self.prs[-1]["title"] = "Automated cherry pick of #1"

    def tearDown(self):
        for name, value in self.saved.items():
            setattr(gc, name, value)
        gc.changelog_release.derived_notes = self.saved_derived
        gc.changelog_release.git_show = self.saved_show
        gc.changelog_release.benchmark_notes = self.saved_benchmark
        gc.release_branch_cut = self.saved_cut
        gc.merged_prs_since = self.saved_merged
        os.environ.clear()
        os.environ.update(self.saved_env)

    @staticmethod
    def _pr(number, body, merged_at, labels=()):
        return {
            "number": number, "title": f"PR {number}", "body": body,
            "user": {"login": f"dev{number}", "type": "User"}, "assignees": [],
            "labels": [{"name": label} for label in labels],
            "pull_request": {"merged_at": merged_at},
        }

    def _payload(self):
        import json
        return json.loads((self.out / "sections.json").read_text())

    def test_create_reads_go_version_derived_notes_and_flags(self):
        gc.main()
        content = self.changelog.read_text()
        payload = self._payload()
        self.assertIn("v12.1 is built with Go ``v1.27.1``.", content)
        self.assertIn("Pre-packaged Calls plugin version", content)
        self.assertNotIn("[[N", content)
        self.assertEqual(payload["schema_version"], 2)
        self.assertEqual(payload["derived_sources"], ["plugin:mattermost-plugin-calls@v1.12.6"])
        self.assertEqual([pr["source"] for pr in payload["prs_flagged"]], ["mattermost/mattermost#4"])
        self.assertEqual(payload["metrics"]["prs_merged"], 5)
        self.assertEqual(payload["metrics"]["prs_flagged"], 1)
        self.assertIn("plugin:mattermost-plugin-calls@v1.12.6", (self.out / "pr_body.md").read_text())
        summary = (self.out / "summary.md").read_text()
        self.assertIn("### Release notes: 2 of 5 merged PRs have one (40%)", summary)
        self.assertIn("⏳ Missing: 1, by owner", summary)
        self.assertIn("@dev4 (1): [mattermost/mattermost#4](https://github.com/mattermost/mattermost/pull/4)", summary)
        self.assertIn("2 PR(s) intentionally have no note.", summary)
        self.assertIn("✅ **Go version** (ready): v1.27.1 from origin/release-12.1", summary)
        self.assertIn("✅ **Pre-packaged plugins** (ready): 1 plugin(s) bumped or removed", summary)
        self.assertIn("➖ **WebSocket events** (no changes this release): none in the release diff", summary)
        self.assertIn("⏳ **Benchmarking** (not yet checked)", summary)
        self.assertIn("Generator status: ready to run", summary)
        self.assertIn("✅ **1 link(s)** (pass): every page and heading exists", summary)
        self.assertEqual(payload["readiness"]["missing_by_owner"], [{"owner": "dev4", "sources": ["mattermost/mattermost#4"]}])

        with self.assertRaises(RuntimeError) as caught:
            gc.main()
        self.assertIn("already has a v12.1 entry", str(caught.exception))
        os.environ["DRY_RUN"] = "true"
        gc.main()

    def test_release_day_is_tbd_on_a_scheduled_run_without_a_date(self):
        del os.environ["RELEASE_DATE"]
        os.environ["EVENT_NAME"] = "schedule"
        gc.main()
        self.assertIn("**Release day: TBD**", self.changelog.read_text())
        check = next(c for c in self._payload()["readiness"]["preflight"] if c["check"] == "Release day")
        self.assertEqual((check["status"], check["blocking"]), ("unknown", False))
        self.assertIn("Set the Release day line on the changelog PR before it merges.", (self.out / "summary.md").read_text())

        os.environ["EVENT_NAME"] = "workflow_dispatch"
        self.changelog.unlink()
        gc.main()
        self.assertIn(f"**Release day: {gc.date.today():%Y-%m-%d}**", self.changelog.read_text())
        self.assertNotIn("Release day", [c["check"] for c in self._payload()["readiness"]["preflight"]])

    def test_docs_link_is_sent_with_the_note_and_reported(self):
        self.details[1] = {"head_ref": "MM-123-feature", "files": [{
            "filename": "docs/main/administration-guide/manage/admin/feature.mdx", "status": "added",
            "patch": "+# Feature\n+\n+Use the feature.\n",
        }]}
        pages = {"docs/main/administration-guide/manage/admin/feature.mdx": "---\ntitle: Feature\n---\n# Feature\n"}
        gc.changelog_release.git_show = lambda ref, path: pages.get(path, "FROM golang:1.27.1-bookworm\n")
        self.site_pages.update(pages)
        sent = []

        def polish(notes):
            sent.extend(notes)
            url = next(n["docs_url"] for n in notes if n.get("docs_url"))
            return (f"### Improvements\n\n#### Administration\n - Added the [feature]({url}). [[N1]]\n"
                    " - Fixed an issue found later. [[N2]]\n - Pre-packaged Calls plugin version [v1.12.6](https://example.com). [[N3]]\n"), True
        gc.polish_with_ai = polish
        gc.main()
        url = "https://docs.mattermost.com/administration-guide/manage/admin/feature"
        self.assertEqual([n.get("docs_url") for n in sent], [url, None, None])
        self.assertIn(f"[feature]({url})", self.changelog.read_text())
        link = self._payload()["readiness"]["doc_links"][0]
        self.assertEqual(link["used_in"], ["Administration"])
        self.assertIn("changed in the same PR, which added the page", link["basis"])
        self.assertIn(f"is documented in [Feature]({url}) (linked in Administration)", (self.out / "summary.md").read_text())

    def test_docs_link_on_another_prs_bullet_moves_to_the_prs_own_bullet(self):
        self.details[1] = {"head_ref": "MM-123-feature", "files": [{
            "filename": "docs/main/administration-guide/manage/admin/feature.mdx", "status": "added",
            "patch": "+# Feature\n+\n+Use the feature.\n",
        }]}
        pages = {"docs/main/administration-guide/manage/admin/feature.mdx": "---\ntitle: Feature\n---\n# Feature\n"}
        gc.changelog_release.git_show = lambda ref, path: pages.get(path, "FROM golang:1.27.1-bookworm\n")
        self.site_pages.update(pages)

        def polish(notes):
            url = next(n["docs_url"] for n in notes if n.get("docs_url"))
            return (f"### Improvements\n\n#### Administration\n - Added the feature. [[N1]]\n"
                    f" - Extended the [feature]({url}). [[N2]]\n - Pre-packaged Calls plugin version [v1.12.6](https://example.com). [[N3]]\n"), True
        gc.polish_with_ai = polish
        gc.main()
        url = "https://docs.mattermost.com/administration-guide/manage/admin/feature"
        content = self.changelog.read_text()
        self.assertIn(f" - Added the feature. See the [Feature]({url}) documentation for details.\n", content)
        self.assertIn(" - Extended the feature.\n", content)
        self.assertEqual(content.count(url), 1)
        link = self._payload()["readiness"]["doc_links"][0]
        self.assertEqual((link["used_in"], link["linked_elsewhere"]), (["Administration"], []))
        self.assertNotIn("(no bullet links it)", (self.out / "summary.md").read_text())

    def test_a_docs_pr_outside_the_milestone_that_links_the_pr_gives_its_page(self):
        # Docs that land after the code: #900 is in no milestone and links #1.
        self.merged_since = {
            "mattermost/mattermost#900": {"title": "Docs for the feature", "body": "Documents https://github.com/mattermost/mattermost/pull/1."},
            "mattermost/mattermost#901": {"title": "MM-123 other docs", "body": "Unrelated."},  # a Jira key alone is not enough
        }
        self.details[900] = {"head_ref": "docs-feature", "files": [{
            "filename": "docs/main/administration-guide/manage/admin/feature.mdx", "status": "added",
            "patch": "+# Feature\n+\n+Use the feature.\n"}]}
        self.details[901] = {"head_ref": "MM-123-docs", "files": [{
            "filename": "docs/main/administration-guide/manage/admin/other.mdx", "status": "added", "patch": "+# Other\n"}]}
        self.prs[0]["head_ref"] = "MM-123-feature"
        pages = {"docs/main/administration-guide/manage/admin/feature.mdx": "---\ntitle: Feature\n---\n# Feature\n",
                 "docs/main/administration-guide/manage/admin/other.mdx": "---\ntitle: Other\n---\n# Other\n"}
        gc.changelog_release.git_show = lambda ref, path: pages.get(path, "FROM golang:1.27.1-bookworm\n")
        self.site_pages.update(pages)
        gc.main()
        link, = self._payload()["readiness"]["doc_links"]
        self.assertEqual((link["source"], link["url"]),
                         ("mattermost/mattermost#1", "https://docs.mattermost.com/administration-guide/manage/admin/feature"))
        self.assertIn("docs PR mattermost/mattermost#900, which links the PR (outside the milestone)", link["basis"])

    def test_docs_line_outranks_the_followed_page_and_is_checked(self):
        self.details[1] = {"head_ref": "MM-123-feature", "files": [{
            "filename": "docs/main/administration-guide/manage/admin/feature.mdx", "status": "added",
            "patch": "+# Feature\n+\n+Use the feature.\n",
        }]}
        pages = {
            "docs/main/administration-guide/manage/admin/feature.mdx": "---\ntitle: Feature\n---\n# Feature\n",
            "docs/main/end-user-guide/named.mdx": "---\ntitle: Named page\n---\n## Turn it on\n",
        }
        gc.changelog_release.git_show = lambda ref, path: pages.get(path, "FROM golang:1.27.1-bookworm\n")
        self.site_pages.update(pages)
        self.prs[0]["body"] = NOTE_BODY.replace("Added a thing.", "Added the first thing.\nDocs: /end-user-guide/named#turn-it-on")
        self.prs[1]["body"] = NOTE_BODY.replace("Added a thing.", "Fixed an issue found later.\nDocs: /end-user-guide/named#gone")
        sent = []

        def polish(notes):
            sent.extend(notes)
            return "### Improvements\n\n#### Administration\n" + "".join(f" - {n['text']} [[{n['id']}]]\n" for n in notes), True
        gc.polish_with_ai = polish
        gc.main()
        named = "https://docs.mattermost.com/end-user-guide/named#turn-it-on"
        self.assertEqual([n["text"] for n in sent][:2], ["Added the first thing.", "Fixed an issue found later."])
        self.assertEqual([n.get("docs_url") for n in sent][:2], [named, None])
        readiness = self._payload()["readiness"]
        self.assertEqual(readiness["doc_links"], [{
            "source": "mattermost/mattermost#1", "url": named, "title": "Named page",
            "basis": "named on the Docs: line of the PR's release note", "used_in": ["Administration"], "linked_elsewhere": [],
        }])
        self.assertEqual(readiness["doc_links_named_broken"][0]["source"], "mattermost/mattermost#2")
        self.assertNotIn("Docs:", self.changelog.read_text())
        summary = (self.out / "summary.md").read_text()
        self.assertIn("❌ **Docs: line of [mattermost/mattermost#2](https://github.com/mattermost/mattermost/pull/2)** (fail)", summary)

    def test_broken_docs_link_in_the_generated_text_is_reported(self):
        gc.polish_with_ai = lambda notes: ((
            "### Improvements\n\n#### Administration\n"
            " - Added [a thing](https://docs.mattermost.com/product-overview/release-policy#no-such-heading). [[N1]]\n"
            " - Fixed an issue found later. [[N2]]\n - Pre-packaged Calls plugin version [v1.12.6](https://example.com). [[N3]]\n"
        ), True)
        gc.main()
        broken = self._payload()["readiness"]["broken_links"]
        self.assertEqual([b["url"] for b in broken],
                         ["https://docs.mattermost.com/product-overview/release-policy#no-such-heading"])
        self.assertIn("❌ **https://docs.mattermost.com/product-overview/release-policy#no-such-heading** (fail): "
                      "docs/main/product-overview/release-policy.mdx has no heading or id that gives #no-such-heading",
                      (self.out / "summary.md").read_text())

    def test_unreadable_repo_is_reported_as_unknown_not_missing(self):
        import requests
        gc.REPOS = ["mattermost/mattermost", "mattermost/enterprise"]
        real_lookup = gc.get_milestone_number

        def lookup(repo, title):
            if repo == "mattermost/enterprise":
                response = requests.Response()
                response.status_code = 404
                raise requests.HTTPError(response=response)
            return real_lookup(repo, title)
        gc.get_milestone_number = lookup
        gc.main()
        payload = self._payload()
        self.assertEqual(payload["readiness"]["repos_unaudited"],
                         [{"repo": "mattermost/enterprise", "reason": "HTTP 404 for the workflow token"}])
        summary = (self.out / "summary.md").read_text()
        self.assertIn("❔ **milestone in mattermost/enterprise** (unknown)", summary)
        self.assertIn("❔ Not audited: `mattermost/enterprise`", summary)

        gc.REPOS = ["mattermost/enterprise"]
        with self.assertRaises(RuntimeError):
            gc.main()

    def test_rate_limit_fails_the_run_instead_of_skipping_the_repo(self):
        import requests
        gc.REPOS = ["mattermost/mattermost", "mattermost/enterprise"]
        for headers in ({"X-RateLimit-Remaining": "0"}, {"Retry-After": "60"}):
            def lookup(repo, title, headers=headers):
                response = requests.Response()
                response.status_code = 403
                response.headers.update(headers)
                raise requests.HTTPError(response=response)
            gc.get_milestone_number = lookup
            with self.assertRaises(requests.HTTPError):
                gc.main()

    def test_blocking_preflight_still_writes_the_status(self):
        self.changelog.write_text("---\ntitle: v12\n---\nSome text but no header marker and no entries.\n")
        gc.get_milestone_number = lambda repo, title: None
        with self.assertRaises(RuntimeError) as caught:
            gc.main()
        self.assertIn("Preflight failed", str(caught.exception))
        summary = (self.out / "summary.md").read_text()
        self.assertIn("❌ **mattermost-v12-changelog.mdx** (fail): neither the header marker", summary)
        self.assertIn("❌ **milestone in mattermost/mattermost** (fail): no v12.1.0 milestone", summary)
        self.assertIn("Generator status: NOT READY (preflight failing)", summary)
        self.assertFalse((self.out / "sections.json").exists())

    def test_empty_proposal_still_asks_for_the_list(self):
        self.changelog.write_text(gc.CHANGELOG_HEADER_TEMPLATE.format(major=12) + "\n\n" + ENTRY_V12_1)
        body = self.tmp / "body.md"
        body.write_text("Auto-generated changelog.")
        os.environ.update({
            "MODE": "update", "PR_BODY_FILE": str(body), "RELEASE_BASE_REF": "",
            "SOURCES_SEED_BEFORE": "2026-01-01T00:00:00Z",
        })
        gc.main()
        payload = self._payload()
        self.assertEqual(payload["proposed_sources"], [])
        self.assertEqual((self.out / "pr_body.md").read_text(), "Auto-generated changelog.")
        summary = (self.out / "summary.md").read_text()
        self.assertIn("Action needed: confirm the changelog sources", summary)
        self.assertIn("<!-- changelog-sources:  -->", summary)
        self.assertNotIn("No new release notes", summary)
        self.assertEqual(gc.parse_sources_comment("<!-- changelog-sources:  -->"), set())

    def test_update_proposes_sources_for_a_pr_opened_before_source_tracking(self):
        self.changelog.write_text(gc.CHANGELOG_HEADER_TEMPLATE.format(major=12) + "\n\n" + ENTRY_V12_1)
        body = self.tmp / "body.md"
        original_body = "Auto-generated changelog for milestone `v12.1.0`."
        body.write_text(original_body)
        os.environ.update({"MODE": "update", "PR_BODY_FILE": str(body)})

        with self.assertRaises(RuntimeError):
            gc.main()
        self.assertIn("A reviewer rewrote this bullet completely.", self.changelog.read_text())

        # The inferred list is only proposed: nothing is written and the body is unchanged.
        os.environ["SOURCES_SEED_BEFORE"] = "2026-10-20T05:50:50Z"
        before = self.changelog.read_text()
        gc.main()
        payload = self._payload()
        self.assertEqual(self.changelog.read_text(), before)
        self.assertEqual((self.out / "pr_body.md").read_text(), original_body)
        self.assertFalse(payload["changed"])
        self.assertEqual(payload["sources_added"], [])
        self.assertEqual(payload["proposed_before"], "2026-10-20T05:50:50Z")
        self.assertEqual(payload["proposed_sources"], [
            "mattermost/mattermost#1", "plugin:mattermost-plugin-calls@v1.12.6",
        ])
        summary = (self.out / "summary.md").read_text()
        self.assertIn("Action needed: confirm the changelog sources", summary)
        proposal = gc.render_pr_body("", set(payload["proposed_sources"])).strip()
        self.assertIn(proposal, summary)

        # A reviewer confirms the list and adds it to the body.
        body.write_text(original_body + "\n\n" + proposal + "\n")
        with self.assertRaises(RuntimeError) as caught:
            gc.main()
        self.assertIn("no section to be merged into", str(caught.exception))
        self.assertEqual(self.changelog.read_text(), before)

        gc.polish_with_ai = lambda notes: (
            "### Bug Fixes\n" + "\n".join(f" - {n['text']} [[{n['id']}]]" for n in notes), True
        )
        gc.main()
        after = self.changelog.read_text()
        payload = self._payload()

        self.assertEqual(payload["sources_added"], ["mattermost/mattermost#2"])
        self.assertEqual(payload["derived_sources"], ["plugin:mattermost-plugin-calls@v1.12.6"])
        self.assertEqual(payload["metrics"]["derived_changes"], 0)
        self.assertEqual(payload["proposed_sources"], [])
        self.assertIn("Fixed an issue found later.", after)
        self.assertNotIn("Added the first thing.", after)
        self.assertEqual(after.count("Pre-packaged Calls plugin"), 0)
        before_lines = before.split("\n")
        self.assertTrue(all(line in after.split("\n") for line in before_lines), "update must only insert")
        recorded = gc.parse_sources_comment((self.out / "pr_body.md").read_text())
        self.assertEqual(recorded, {
            "mattermost/mattermost#1", "mattermost/mattermost#2",
            "plugin:mattermost-plugin-calls@v1.12.6",
        })

        body.write_text((self.out / "pr_body.md").read_text())
        gc.main()
        self.assertEqual(self.changelog.read_text(), after)
        self.assertFalse(self._payload()["changed"])

    def _update_with(self, entry, sources):
        self.changelog.write_text(gc.CHANGELOG_HEADER_TEMPLATE.format(major=12) + "\n\n" + entry)
        body = self.tmp / "body.md"
        body.write_text(gc.render_pr_body("Changelog.", set(sources)))
        os.environ.update({"MODE": "update", "PR_BODY_FILE": str(body)})
        gc.main()
        return self.changelog.read_text(), self._payload()

    def _with_v12_2_code(self, base_files=None):
        """The v12.1.0 tag and release-12.2 branch of test_changelog_facts, as this test's base and head refs."""
        import test_changelog_facts as fx
        files = {"v12.0.0": base_files or fx.V12_1, "origin/release-12.1": {**fx.V12_2, fx.cf.ADMIN_DEFINITION_PATH: fx.ADMIN}}

        def show(ref, path):
            if path == gc.changelog_release.BUILDENV_DOCKERFILE:
                return "FROM golang:1.27.1-bookworm\n"
            return files.get(ref, {}).get(path)
        gc.changelog_release.git_show = show
        saved = gc.branch_commits
        self.addCleanup(setattr, gc, "branch_commits", saved)
        commits = {fx.cf.CONFIG_PATH: [
            {"message": "MM-1 Redis TLS (#39001)", "patch": "+\tRedisEnableTLS *bool"},
            {"message": "Cloud preview landing (#39002)", "patch": "+\tPreviewLandingPath *string"},
        ]}
        gc.branch_commits = lambda path, branch, since: commits.get(path, [])
        return fx

    @staticmethod
    def _note_body(note):
        return f"#### Summary\nx\n\n#### Release Note\n```release-note\n{note}\n```\n"

    def test_create_places_checker_lines_and_code_changes_by_code(self):
        fx = self._with_v12_2_code()
        self.prs = [
            self._pr(38637, self._note_body(fx.NOTE_38637), "2026-10-20T10:00:00Z", ["release-note"]),
            self._pr(38885, self._note_body(fx.NOTE_38885), "2026-10-21T10:00:00Z", ["release-note"]),
            self._pr(39500, self._note_body(fx.NOTE_39500), "2026-10-22T10:00:00Z", ["release-note"]),
            self._pr(39502, self._note_body(fx.NOTE_39502), "2026-10-23T10:00:00Z", ["release-note"]),
        ]
        gc.main()
        content = self.changelog.read_text()
        payload = self._payload()
        summary = (self.out / "summary.md").read_text()

        audit = content.split("### Audit Log Event Changes\n", 1)[1].split("\n\n", 1)[0].splitlines()
        self.assertEqual(len(audit), 7)
        self.assertEqual([line.split("``")[1] for line in audit], fx.V12_2_AUDIT_EVENTS)
        api = content.split("### API Changes\n", 1)[1].split("\n\n", 1)[0]
        self.assertEqual(api.count("/missing_values"), 4)
        self.assertIn("``POST /api/v4/properties/groups/{group_name}/{object_type}/fields/{field_id}/missing_values/notify``", api)
        self.assertIn("``POST /api/v4/plugins/public_keys`` (``localAddPluginPublicKey``)", api)

        # The checker's two #38637 settings shipped in the previous release; its text is kept.
        self.assertNotIn("EnableFileIndexing", content)
        self.assertNotIn("AdditionalScopes", content)
        self.assertIn('Added a "brotli" option to the Web Server Mode setting.', content)
        self.assertNotIn("New API file", content)
        rows = {row["ident"]: row for row in payload["readiness"]["facts"]}
        self.assertIn("already in the previous release", rows["ElasticsearchSettings.EnableFileIndexing"]["detail"])
        self.assertIsNone(rows["ElasticsearchSettings.EnableFileIndexing"]["placed"])

        config = content.split("#### config.json\n", 1)[1].split("<Important>", 1)[0]
        self.assertLess(config.index("**Changes to Enterprise Advanced plan:**"), config.index("**Changes to All plans:**"))
        self.assertLess(config.index("RedisEnableTLS"), config.index("**Changes to All plans:**"))
        self.assertGreater(config.index("PreviewLandingPath"), config.index("**Changes to All plans:**"))
        self.assertIn("changed the default value of ``MaxUsersPerTeam`` from ``50`` to ``0``", config)
        self.assertEqual(rows["CacheSettings.RedisEnableTLS"]["pr"], "mattermost/mattermost#39001")
        self.assertEqual(rows["CacheSettings.RedisEnableTLS"]["basis"], "code")
        self.assertEqual(rows["CacheSettings.RedisEnableTLS"]["placed"], "Upgrade Impact / config.json")
        self.assertEqual(rows["AuditEventSearchGlobalAttributeListing"]["pr"], "mattermost/mattermost#39500")
        self.assertIn("If you upgrade from a release earlier than v12.0, please read", content)
        self.assertLess(content.index("</Important>"), content.index("### API Changes"))

        self.assertIn("### Config, audit, API and minimum-version changes:", summary)
        self.assertIn("audit event `AuditEventLocalAddPluginPublicKey` from [mattermost/mattermost#39502]", summary)
        self.assertIn("Basis: found in code, not in a release note.", summary)
        self.assertNotIn("machine-generated", summary)
        recorded = gc.parse_sources_comment((self.out / "pr_body.md").read_text())
        self.assertTrue({"mattermost/mattermost#38885", "config:CacheSettings.RedisEnableTLS@added"} <= recorded)

    def test_update_adds_an_included_prs_missing_audit_events_and_a_raised_minimum(self):
        fx = self._with_v12_2_code(base_files={**self._facts().V12_1, self._facts().cf.SERVER_I18N_PATH: self._facts().i18n("150", "150")})
        self.prs = [self._pr(38885, self._note_body(fx.NOTE_38885), "2026-10-21T10:00:00Z", ["release-note"])]
        entry = ENTRY_V12_1.replace("### Improvements", """### Upgrade Impact

#### config.json
New setting options were added to ``config.json``.
 - **Changes to Enterprise Advanced plan:**
   - Under ``CacheSettings`` in ``config.json``, added ``RedisEnableTLS``, edited by a reviewer.


 - Removed ``LdapSettings.LoginButtonColor`` configuration setting.

#### Compatibility
 - Existing upgrade note.

### Improvements""")
        sources = ["mattermost/mattermost#1", "mattermost/mattermost#2", "mattermost/mattermost#38885",
                   "plugin:mattermost-plugin-calls@v1.12.6", "config-default:TeamSettings.MaxUsersPerTeam@0"]
        content, payload = self._update_with(entry, sources)
        self.assertIn("added ``RedisEnableTLS``, edited by a reviewer.", content)
        self.assertEqual(content.count("RedisEnableTLS"), 1)
        self.assertEqual(content.count("**Changes to"), 2)
        config = content.split("#### config.json\n", 1)[1].split("####", 1)[0]
        self.assertLess(config.index("PreviewLandingPath"), config.index("Removed ``LdapSettings"))
        self.assertNotIn("\n\n\n", content.split("## Release v12.1", 1)[1])
        self.assertNotIn("#### Important Upgrade Notes", content)
        self.assertIn("#### Compatibility\n - Existing upgrade note.\n - Updated the minimum supported Chrome and Edge versions to 156+.", content)
        audit = content.split("### Audit Log Event Changes\n", 1)[1].split("\n\n", 1)[0].splitlines()
        # #38885 is recorded but its events are missing from the entry; the other PRs' events
        # are in no note at all and come from the code. All seven are added, each under its own key.
        self.assertEqual([line.split("``")[1] for line in audit], fx.V12_2_AUDIT_EVENTS)
        recorded = gc.parse_sources_comment((self.out / "pr_body.md").read_text())
        self.assertIn("audit:AuditEventNotifyPropertyFieldMissingValues@added", recorded)
        self.assertIn("audit:AuditEventLocalAddPluginPublicKey@added", recorded)
        rows = {row["ident"]: row for row in payload["readiness"]["facts"]}
        self.assertEqual(rows["AuditEventNotifyPropertyFieldMissingValues"]["basis"], "release note, missing from the entry")
        self.assertEqual(rows["AuditEventNotifyPropertyFieldMissingValues"]["pr"], "mattermost/mattermost#38885")
        self.assertIn("min-version:Chrome@156", recorded)
        self.assertNotIn("MaxUsersPerTeam", content)

    @staticmethod
    def _facts():
        import test_changelog_facts as fx
        return fx

    def test_update_follows_a_go_bump_on_the_release_branch(self):
        prs = ["mattermost/mattermost#1", "mattermost/mattermost#2", "plugin:mattermost-plugin-calls@v1.12.6"]
        content, payload = self._update_with(ENTRY_V12_1.replace("v1.27.1", "v1.26.10"), prs)
        self.assertIn("v12.1 is built with Go ``v1.27.1``.", content)
        self.assertNotIn("v1.26.10", content)
        self.assertTrue(payload["changed"])
        self.assertEqual(payload["sections"], [{"section": "Go Version", "subsection": None, "items": [
            {"text": "v12.1 is built with Go ``v1.27.1``.", "sources": []}]}])
        gap = next(g for g in payload["readiness"]["gaps"] if g["section"] == "Go version")
        self.assertEqual(gap["status"], "ready")
        self.assertIn("the entry said v1.26.10; updated", gap["detail"])

        content, payload = self._update_with(ENTRY_V12_1.replace(" - v12.1 is built with Go ``v1.27.1``.\n", ""), prs)
        self.assertFalse(payload["changed"])
        gap = next(g for g in payload["readiness"]["gaps"] if g["section"] == "Go version")
        self.assertEqual(gap["status"], "needs_review")
        self.assertIn("⚠️ **Go version** (needs a reviewer)", (self.out / "summary.md").read_text())

    def test_update_replaces_a_plugin_version_bumped_again_since_the_last_run(self):
        old = "[v1.12.5](https://github.com/mattermost/mattermost-plugin-calls/releases/tag/v1.12.5)"
        new = "[v1.12.6](https://github.com/mattermost/mattermost-plugin-calls/releases/tag/v1.12.6)"
        entry = ENTRY_V12_1.replace(
            "### Go Version", f"### Open Source Components\n - Reviewer wording for Calls {old}, kept.\n\n### Go Version")
        prs = ["mattermost/mattermost#1", "mattermost/mattermost#2", "plugin:mattermost-plugin-calls@v1.12.5"]
        content, payload = self._update_with(entry, prs)
        self.assertIn(f" - Reviewer wording for Calls {new}, kept.", content)
        self.assertNotIn("v1.12.5", content)
        self.assertEqual(content.count("mattermost-plugin-calls"), 1)
        recorded = gc.parse_sources_comment((self.out / "pr_body.md").read_text())
        self.assertIn("plugin:mattermost-plugin-calls@v1.12.6", recorded)
        self.assertNotIn("plugin:mattermost-plugin-calls@v1.12.5", recorded)
        self.assertEqual(payload["sections"][0]["section"], "Open Source Components")
        self.assertEqual(payload["metrics"]["bullets_corrected"], 1)
        self.assertEqual(payload["readiness"]["reconciled"][0]["status"], "replaced")

    def test_update_leaves_an_ambiguous_plugin_bullet_for_a_reviewer(self):
        entry = ENTRY_V12_1.replace(
            "### Go Version", "### Open Source Components\n - Calls was rewritten without its link.\n\n### Go Version")
        prs = ["mattermost/mattermost#1", "mattermost/mattermost#2",
               "plugin:mattermost-plugin-calls@v1.12.5", "websocket:gone@added"]
        content, payload = self._update_with(entry, prs)
        self.assertNotIn("v1.12.6", content)
        self.assertFalse(payload["changed"])
        recorded = gc.parse_sources_comment((self.out / "pr_body.md").read_text())
        self.assertEqual(recorded, set(prs))
        results = {item["source"]: item for item in payload["readiness"]["reconciled"]}
        self.assertEqual({item["status"] for item in results.values()}, {"needs_review"})
        self.assertIn("replace `plugin:mattermost-plugin-calls@v1.12.5` with `plugin:mattermost-plugin-calls@v1.12.6`",
                      results["plugin:mattermost-plugin-calls@v1.12.5"]["remedy"])
        self.assertIn("no longer in the release diff", results["websocket:gone@added"]["detail"])
        self.assertEqual(payload["metrics"]["bullets_needing_review"], 2)

    def test_create_puts_the_plugin_bullet_at_the_top_of_user_interface(self):
        gc.polish_with_ai = lambda notes: (self.FIRST_ANSWER + "### Bug Fixes\n - Fixed an issue found later. [[N2]]\n", True)
        gc.main()
        content = self.changelog.read_text()
        ui = content[content.index("#### User Interface"):]
        self.assertLess(ui.index("Pre-packaged Calls plugin version"), ui.index("Added the first thing."))

    def _update_with_plugin_at_the_bottom(self, edited: bool):
        entry = ENTRY_V12_1.replace(" - A reviewer rewrote this bullet completely.\n",
                                    " - A reviewer rewrote this bullet completely.\n" + PLUGIN_CALLS + "\n")
        saved = gc.edited_by_a_person
        gc.edited_by_a_person = lambda path, bot_email, log=None: edited
        try:
            prs = ["mattermost/mattermost#1", "mattermost/mattermost#2", "plugin:mattermost-plugin-calls@v1.12.6"]
            return self._update_with(entry, prs)
        finally:
            gc.edited_by_a_person = saved

    def test_update_moves_plugin_bullets_up_when_no_person_edited_since_the_bot(self):
        content, payload = self._update_with_plugin_at_the_bottom(edited=False)
        ui = content[content.index("#### User Interface"):]
        self.assertLess(ui.index("Pre-packaged Calls"), ui.index("A reviewer rewrote this bullet"))
        self.assertTrue(payload["changed"])
        self.assertEqual(payload["readiness"]["plugin_bullets"], {"moved": 1, "left": 0})
        self.assertIn("Moved 1 plugin bullet(s) from lower in User Interface to its top", (self.out / "summary.md").read_text())

    def test_update_leaves_a_person_s_order_alone(self):
        content, payload = self._update_with_plugin_at_the_bottom(edited=True)
        ui = content[content.index("#### User Interface"):]
        self.assertLess(ui.index("A reviewer rewrote this bullet"), ui.index("Pre-packaged Calls"))
        self.assertFalse(payload["changed"])
        self.assertEqual(payload["readiness"]["plugin_bullets"], {"moved": 0, "left": 1})
        self.assertIn("left where they are; move them to the top by hand", (self.out / "summary.md").read_text())

    def test_create_reports_the_go_bullet_in_sections(self):
        gc.main()
        go = [group for group in self._payload()["sections"] if group["section"] == "Go Version"]
        self.assertEqual(go, [{"section": "Go Version", "subsection": None, "items": [
            {"text": "v12.1 is built with Go ``v1.27.1``.", "sources": []}]}])


    # Notes in these tests: N1 is PR 1, N2 is PR 2, N3 is the derived Calls plugin note.
    FIRST_ANSWER = ("### Improvements\n\n#### User Interface\n - Added the first thing. [[N1]]\n"
                    " - Pre-packaged Calls plugin version [v1.12.6](https://example.com). [[N3]]\n")
    RETRY_ANSWER = "### Bug Fixes\n - Fixed an issue found later. [[N2]]\n"

    def _polish_dropping_n2(self):
        self.asked = []
        gc.polish_with_ai = lambda notes: (self.FIRST_ANSWER, True)

        def place(notes):
            self.asked.append([note["id"] for note in notes])
            return self.RETRY_ANSWER, True
        gc.place_missing_with_ai = place

    def _recorded(self):
        return gc.parse_sources_comment((self.out / "pr_body.md").read_text())

    def test_a_note_the_model_drops_is_placed_by_the_retry(self):
        self._polish_dropping_n2()
        gc.main()
        self.assertEqual(self.asked, [["N2"]], "only the dropped note is sent back")
        content = self.changelog.read_text()
        self.assertIn("### Bug Fixes\n - Fixed an issue found later.", content)
        self.assertNotIn("[[N", content)
        payload = self._payload()
        self.assertEqual(payload["readiness"]["not_placed"], [])
        self.assertEqual(payload["sources_unattributed"], [])
        self.assertIn("mattermost/mattermost#2", self._recorded())
        self.assertNotIn("Not placed by the model", (self.out / "summary.md").read_text())
        self.assertNotIn("did not place", (self.out / "pr_body.md").read_text())

    def test_a_note_the_retry_also_drops_is_listed_and_not_recorded(self):
        gc.polish_with_ai = lambda notes: (self.FIRST_ANSWER, True)
        gc.place_missing_with_ai = lambda notes: ("### Bug Fixes\n - Something unrelated. [[N9]]\n", True)
        gc.main()
        content = self.changelog.read_text()
        self.assertIn("Added the first thing.", content)
        self.assertNotIn("Fixed an issue found later", content)
        payload = self._payload()
        self.assertEqual(payload["sources_unattributed"], ["mattermost/mattermost#2"])
        self.assertEqual([(n["source"], n["recorded"]) for n in payload["readiness"]["not_placed"]],
                         [("mattermost/mattermost#2", False)])
        self.assertEqual(payload["metrics"]["notes_not_placed"], 1)
        self.assertEqual(self._recorded(), {"mattermost/mattermost#1", "plugin:mattermost-plugin-calls@v1.12.6"})
        body = (self.out / "pr_body.md").read_text()
        self.assertIn("did not place", body)
        self.assertIn("- [ ] `mattermost/mattermost#2`: Fixed an issue found later.", body)
        self.assertIn("### Not placed by the model: 1 note(s)", (self.out / "summary.md").read_text())

    def test_a_dry_run_reports_the_dropped_note_and_still_writes_the_preview(self):
        os.environ["DRY_RUN"] = "true"
        gc.polish_with_ai = lambda notes: (self.FIRST_ANSWER, True)
        gc.place_missing_with_ai = lambda notes: ("", True)
        gc.main()
        self.assertIn("Added the first thing.", (self.out / "entry.mdx").read_text())
        self.assertIn("### Not placed by the model: 1 note(s)", (self.out / "summary.md").read_text())
        self.assertNotIn("did not place", (self.out / "pr_body.md").read_text())
        self.assertNotIn("mattermost/mattermost#2", self._recorded())

    def test_a_retry_answer_with_no_section_is_discarded(self):
        gc.polish_with_ai = lambda notes: (self.FIRST_ANSWER, True)
        gc.place_missing_with_ai = lambda notes: (" - Fixed an issue found later. [[N2]]\n", True)
        gc.main()
        self.assertNotIn("Fixed an issue found later", self.changelog.read_text())
        self.assertNotIn("mattermost/mattermost#2", self._recorded())
        self.assertEqual(len(self._payload()["readiness"]["not_placed"]), 1)

    def test_one_bullet_can_carry_several_markers_without_a_retry(self):
        self.asked = []
        gc.polish_with_ai = lambda notes: (
            "### Improvements\n\n#### User Interface\n - Added the first thing and fixed a later issue. [[N1]][[N2]]\n"
            " - Pre-packaged Calls plugin version [v1.12.6](https://example.com). [[N3,N3]]\n", True)
        gc.place_missing_with_ai = lambda notes: self.asked.append(notes) or ("", True)
        gc.main()
        self.assertEqual(self.asked, [])
        self.assertEqual(self._payload()["readiness"]["not_placed"], [])
        self.assertTrue({"mattermost/mattermost#1", "mattermost/mattermost#2"} <= self._recorded())
        item = next(i for group in self._payload()["sections"] for i in group["items"] if "first thing" in i["text"])
        self.assertEqual(item["sources"], ["mattermost/mattermost#1", "mattermost/mattermost#2"])

    def test_an_opt_out_label_wins_over_a_release_note_block(self):
        self.prs.append(self._pr(6, NOTE_BODY.replace("Added a thing.", "Should not be in the changelog."),
                                 "2026-10-19T14:00:00Z", ["release-note", "Changelog/Not Needed"]))
        sent = []

        def polish(notes):
            sent.extend(notes)
            return gc._raw_bullets(notes), False
        gc.polish_with_ai = polish
        gc.main()
        self.assertEqual(len(sent), 3)
        self.assertNotIn("Should not be in the changelog.", self.changelog.read_text())
        payload = self._payload()
        self.assertIn("mattermost/mattermost#6", [pr["source"] for pr in payload["prs_without_notes"]])
        self.assertNotIn("mattermost/mattermost#6", [pr["source"] for pr in payload["prs_flagged"]])
        self.assertNotIn("mattermost/mattermost#6", self._recorded())

    def test_a_repeated_bullet_in_the_retry_answer_is_not_inserted_twice(self):
        gc.polish_with_ai = lambda notes: (self.FIRST_ANSWER, True)
        gc.place_missing_with_ai = lambda notes: (
            "### Improvements\n\n#### User Interface\n - Added the first thing. [[N1]]\n"
            "### Bug Fixes\n - Fixed an issue found later. [[N2]]\n", True)
        gc.main()
        content = self.changelog.read_text()
        self.assertEqual(content.count("Added the first thing."), 1)
        self.assertEqual(content.count("Fixed an issue found later."), 1)
        self.assertEqual(len(self._payload()["sections"]), 3)

    def test_a_note_placed_only_under_go_version_is_not_recorded(self):
        gc.polish_with_ai = lambda notes: (
            self.FIRST_ANSWER + "\n### Go Version\n - Built with a newer Go. [[N2]]\n", True)
        gc.place_missing_with_ai = lambda notes: ("", True)
        gc.main()
        self.assertNotIn("Built with a newer Go.", self.changelog.read_text())
        self.assertNotIn("mattermost/mattermost#2", self._recorded())
        self.assertEqual([n["source"] for n in self._payload()["readiness"]["not_placed"]], ["mattermost/mattermost#2"])

    def test_update_reports_a_body_change_when_only_the_not_placed_list_is_new(self):
        entry = ENTRY_V12_1
        self.changelog.write_text(entry)
        body = self.tmp / "body.md"
        body.write_text(gc.render_pr_body("Body\n", {"mattermost/mattermost#1", "plugin:mattermost-plugin-calls@v1.12.6"}))
        os.environ.update({"MODE": "update", "PR_BODY_FILE": str(body)})
        gc.polish_with_ai = lambda notes: ("### Bug Fixes\n", True)
        gc.place_missing_with_ai = lambda notes: ("", True)
        gc.main()
        self.assertEqual(self.changelog.read_text(), entry)
        self.assertIn("did not place", (self.out / "pr_body.md").read_text())
        self.assertIn("body_changed=true", (self.tmp / "gh_output").read_text())


    def test_update_keeps_a_recorded_prs_unplaced_note_on_the_list_until_it_is_ticked(self):
        self.changelog.write_text(ENTRY_V12_1)
        sources = {"mattermost/mattermost#1", "mattermost/mattermost#2", "plugin:mattermost-plugin-calls@v1.12.6"}
        listed = gc.render_not_placed(gc.render_pr_body("Body\n", sources),
                                      [{"source": "mattermost/mattermost#1", "text": "Second note of PR 1."}], sources)
        body = self.tmp / "body.md"
        body.write_text(listed)
        os.environ.update({"MODE": "update", "PR_BODY_FILE": str(body)})
        gc.polish_with_ai = lambda notes: ("### Bug Fixes\n", True)
        gc.place_missing_with_ai = lambda notes: ("", True)
        gc.main()  # PR #1 is recorded, so it isn't sent again: the list must still name its note
        self.assertIn("- [ ] `mattermost/mattermost#1`: Second note of PR 1.", (self.out / "pr_body.md").read_text())
        body.write_text((self.out / "pr_body.md").read_text().replace("- [ ] `mattermost", "- [x] `mattermost"))
        gc.main()  # a reviewer added it by hand and ticked it
        self.assertNotIn("Second note of PR 1", (self.out / "pr_body.md").read_text())
        self.assertIn("body_changed=true", (self.tmp / "gh_output").read_text())

    def test_update_drops_a_listed_note_once_a_later_run_places_it(self):
        self.changelog.write_text(ENTRY_V12_1)
        sources = {"mattermost/mattermost#1", "plugin:mattermost-plugin-calls@v1.12.6"}
        listed = gc.render_not_placed(gc.render_pr_body("Body\n", sources),
                                      [{"source": "mattermost/mattermost#2", "text": "Fixed an issue found later."}])
        body = self.tmp / "body.md"
        body.write_text(listed)
        os.environ.update({"MODE": "update", "PR_BODY_FILE": str(body)})
        gc.polish_with_ai = lambda notes: ("### Bug Fixes\n" + "".join(
            f" - {' '.join(n['text'].split())} [[{n['id']}]]\n" for n in notes), True)
        gc.place_missing_with_ai = lambda notes: ("", True)
        gc.main()  # PR #2 is sent again and placed this time
        out = (self.out / "pr_body.md").read_text()
        self.assertIn("mattermost/mattermost#2", gc.parse_sources_comment(out))
        self.assertNotIn("did not place", out)

    def test_a_note_only_under_go_version_is_retried(self):
        gc.polish_with_ai = lambda notes: (self.FIRST_ANSWER + "\n### Go Version\n - Go bump. [[N2]]\n", True)
        asked = []
        gc.place_missing_with_ai = lambda notes: asked.append([n["id"] for n in notes]) or (self.RETRY_ANSWER, True)
        gc.main()
        self.assertEqual(asked, [["N2"]])
        self.assertIn("Fixed an issue found later.", self.changelog.read_text())
        self.assertIn("mattermost/mattermost#2", self._recorded())

    def test_a_failed_retry_request_does_not_stop_the_run(self):
        gc.polish_with_ai = lambda notes: (self.FIRST_ANSWER, True)

        def fail(notes):
            raise ConnectionError("down")
        gc.place_missing_with_ai = fail
        gc.main()
        self.assertIn("Added the first thing.", self.changelog.read_text())
        self.assertEqual(len(self._payload()["readiness"]["not_placed"]), 1)

    def test_a_retry_answer_keeps_valid_bullets_next_to_a_bullet_with_no_section(self):
        gc.polish_with_ai = lambda notes: (self.FIRST_ANSWER, True)
        gc.place_missing_with_ai = lambda notes: (" - Orphan before any heading. [[N2]]\n" + self.RETRY_ANSWER, True)
        gc.main()
        content = self.changelog.read_text()
        self.assertIn("Fixed an issue found later.", content)
        self.assertNotIn("Orphan before any heading", content)

    def test_a_retry_that_repeats_only_improvements_adds_no_empty_section(self):
        text = gc.drop_bulletless_sections(gc.keep_requested_bullets(gc.normalize_formatting(
            "### Improvements\nSee BLOG_POST_LINK on the highlights.\n#### User Interface\n - Repeated. [[N1]]\n"
            "### Bug Fixes\n - Wanted. [[N2]]\n"), {"N2"}))
        self.assertNotIn("Improvements", text)
        self.assertIn("### Bug Fixes\n - Wanted. [[N2]]", text)

    def test_a_note_placed_in_two_sections_is_kept_in_the_first(self):
        gc.polish_with_ai = lambda notes: (
            "### Improvements\n\n#### User Interface\n - Added the first thing. [[N1]]\n"
            " - Pre-packaged Calls plugin version [v1.12.6](https://example.com). [[N3]]\n"
            "#### Administration\n - Added the first thing again. [[N1]]\n - Combined with a new note. [[N1,N2]]\n"
            "### Bug Fixes\n - Added the first thing, once more. [[N1]]\n", True)
        gc.main()
        content = self.changelog.read_text()
        self.assertEqual(content.count("Added the first thing"), 1)
        self.assertIn("Combined with a new note.", content)
        self.assertEqual(self._payload()["readiness"]["not_placed"], [])

    def test_a_note_that_only_restates_a_listed_migration_gets_no_bullet(self):
        migration = {"source": "migration:000238_add_number_to_property_field_type", "derived": True,
                     "text": "Database schema migration 000238.",
                     "fallback": "Added database migration ``000238_add_number_to_property_field_type``."}
        saved = gc.changelog_release.derived_notes
        gc.changelog_release.derived_notes = lambda base, head: saved(base, head) + [migration]
        self.prs[1] = self._pr(2, NOTE_BODY.replace("Added a thing.", "Added migration 000238."),
                               "2026-10-21T10:00:00Z")
        sent = []

        def polish(notes):
            sent.extend(note["source"] for note in notes)
            return gc._raw_bullets(notes), False
        gc.polish_with_ai = polish
        gc.main()
        self.assertNotIn("mattermost/mattermost#2", sent)
        self.assertNotIn("Added migration 000238", self.changelog.read_text())
        self.assertIn("mattermost/mattermost#2", self._recorded())
        self.assertEqual(self._payload()["readiness"]["restated"],
                         [{"source": "mattermost/mattermost#2", "migration": "000238_add_number_to_property_field_type"}])
        self.assertIn("### Notes that only restate a migration: 1", (self.out / "summary.md").read_text())

    def test_a_note_that_only_restates_the_go_version_gets_no_bullet(self):
        # #40741's note became a "#### Compatibility" bullet beside the Go Version section on #40345.
        self.prs[1] = self._pr(2, NOTE_BODY.replace("Added a thing.", "Updated the Go runtime from 1.27.0 to 1.27.1."),
                               "2026-10-21T10:00:00Z")
        sent = []

        def polish(notes):
            sent.extend(note["source"] for note in notes)
            return gc._raw_bullets(notes), False
        gc.polish_with_ai = polish
        gc.main()
        self.assertNotIn("mattermost/mattermost#2", sent)
        content = self.changelog.read_text()
        self.assertIn("v12.1 is built with Go ``v1.27.1``.", content)
        self.assertNotIn("Go runtime", content)
        self.assertIn("mattermost/mattermost#2", self._recorded())
        readiness = self._payload()["readiness"]
        self.assertEqual(readiness["restated_go"], ["mattermost/mattermost#2"])
        self.assertEqual(readiness["restated"], [])
        self.assertIn("### Notes that only restate the Go version: 1", (self.out / "summary.md").read_text())

    def test_a_go_note_is_kept_when_the_go_version_comes_only_from_the_previous_entry(self):
        self.prs[1] = self._pr(2, NOTE_BODY.replace("Added a thing.", "Updated Go to 1.27.2."), "2026-10-21T10:00:00Z")
        os.environ.pop("GO_VERSION", None)
        gc.changelog_release.git_show = lambda ref, path: None
        sent = []

        def polish(notes):
            sent.extend(note["source"] for note in notes)
            return gc._raw_bullets(notes), False
        gc.polish_with_ai = polish
        gc.main()
        self.assertIn("mattermost/mattermost#2", sent)
        self.assertIn("Updated Go to 1.27.2.", self.changelog.read_text())
        self.assertEqual(self._payload()["readiness"]["restated_go"], [])

    def test_a_note_whose_pr_added_a_listed_migration_tells_the_model_so(self):
        migration = {"source": "migration:000241_move_access_control_group_to_v3", "derived": True,
                     "text": "Database schema migration 000241.", "fallback": "Added database migration ``000241``."}
        saved = gc.changelog_release.derived_notes
        gc.changelog_release.derived_notes = lambda base, head: saved(base, head) + [migration]
        self.details[1] = {"head_ref": "dk-pfp-5-cutover", "files": [],
                           "migrations": ["000241_move_access_control_group_to_v3", "000099_not_in_this_release"]}
        sent = []

        def polish(notes):
            sent.extend(notes)
            return gc._raw_bullets(notes), False
        gc.polish_with_ai = polish
        gc.main()
        note = next(n for n in sent if n["source"] == "mattermost/mattermost#1")
        self.assertEqual(note["context"], "This PR added the migration ``000241_move_access_control_group_to_v3``, "
                                          "listed under Database Schema Changes.")
        self.assertIn(note["context"], gc._notes_text([note]))
        self.assertNotIn("listed under Database Schema Changes", self.changelog.read_text())  # model context only

    def test_a_note_whose_pr_changed_no_web_app_code_tells_the_model_so(self):
        # #39631's "Updated channel update handling." went under User Interface though it changed only the server.
        self.prs[1] = self._pr(2, NOTE_BODY.replace("Added a thing.", "Updated channel update handling."), "2026-10-21T10:00:00Z")
        self.prs.append(self._pr(6, NOTE_BODY.replace("Added a thing.", "Pre-packaged Jira plugin version v5.1.1."),
                                 "2026-10-22T10:00:00Z"))
        self.details[1] = {"head_ref": "ui", "files": [], "webapp": True}
        self.details[2] = {"head_ref": "server", "files": [], "webapp": False}
        self.details[6] = {"head_ref": "jira", "files": [], "webapp": False}
        sent = []

        def polish(notes):
            sent.extend(notes)
            return gc._raw_bullets(notes), False
        gc.polish_with_ai = polish
        gc.main()
        context = {n["source"]: n.get("context") for n in sent}
        self.assertEqual(context["mattermost/mattermost#2"], gc.NO_WEBAPP_CONTEXT)
        self.assertIsNone(context["mattermost/mattermost#1"])
        self.assertIsNone(context["mattermost/mattermost#6"])  # plugin bumps lead User Interface
        self.assertIn(gc.NO_WEBAPP_CONTEXT, gc._notes_text([n for n in sent if n["source"] == "mattermost/mattermost#2"]))
        self.assertNotIn(gc.NO_WEBAPP_CONTEXT, self.changelog.read_text())
        self.assertIn(gc.NO_WEBAPP_CONTEXT, gc.SYSTEM_PROMPT)

    def test_pr_details_say_whether_the_pr_changed_the_web_app(self):
        class Response:
            def __init__(self, data):
                self.data = data

            def raise_for_status(self):
                pass

            def json(self):
                return self.data

        pages = {}

        def get(url, timeout, params=None):
            if url.endswith("/files"):
                return Response(pages[params["page"]])
            return Response({"head": {"ref": "b"}})
        details = self.saved["get_pr_details"]
        saved = gc.SESSION.get
        gc.SESSION.get = get
        try:
            pages = {1: [{"filename": f"server/f{i}.go"} for i in range(100)], 2: [{"filename": "webapp/a.tsx"}]}
            self.assertTrue(details("mattermost/mattermost", 1)["webapp"])
            pages = {1: [{"filename": "server/a.go"}, {"filename": "docs/main/a.mdx", "status": "modified"}]}
            self.assertFalse(details("mattermost/mattermost", 1)["webapp"])
            self.assertNotIn("webapp", details("mattermost/enterprise", 1))
        finally:
            gc.SESSION.get = saved

    def test_an_endpoint_line_the_router_lacks_is_flagged_not_printed(self):
        self.prs[0] = self._pr(1, NOTE_BODY.replace("Added a thing.", "Removed the unused usage API.\n"
                                                    "Removed `GET /posts` (`getPostsUsage`) API endpoint."),
                               "2026-10-19T10:00:00Z")
        saved = gc.endpoints_at
        gc.endpoints_at = lambda ref: set()  # neither release's router has the route
        self.addCleanup(setattr, gc, "endpoints_at", saved)
        gc.main()
        content = self.changelog.read_text()
        self.assertIn("Removed the unused usage API.", content)
        self.assertNotIn("GET /posts", content)
        flagged = [q for q in self._payload()["readiness"]["note_quality"] if q["reason"] == gc.UNRESOLVED_ENDPOINT]
        self.assertEqual(flagged, [{"source": "mattermost/mattermost#1", "title": self.prs[0]["title"],
                                    "reason": gc.UNRESOLVED_ENDPOINT, "excerpt": "Removed GET /posts (getPostsUsage)"}])


# The router as v12.1.0 had it, for the endpoints #39519, #39523, #39527 and #39528 removed.
API_GO = (
    "\tapi.BaseRoutes.APIRoot = srv.Router.PathPrefix(model.APIURLSuffix).Subrouter()\n"
    "\tapi.BaseRoutes.Cloud = api.BaseRoutes.APIRoot.PathPrefix(\"/cloud\").Subrouter()\n"
    "\tapi.BaseRoutes.Usage = api.BaseRoutes.APIRoot.PathPrefix(\"/usage\").Subrouter()\n"
    "\tapi.BaseRoutes.HostedCustomer = api.BaseRoutes.APIRoot.PathPrefix(\"/hosted_customer\").Subrouter()\n"
)
ROUTER_V12_1 = {
    "server/channels/api4/api.go": API_GO,
    "server/channels/api4/usage.go": (
        "\tapi.BaseRoutes.Usage.Handle(\"/posts\", api.APISessionRequired(getPostsUsage)).Methods(http.MethodGet)\n"
        "\tapi.BaseRoutes.Usage.Handle(\"/storage\", api.APISessionRequired(getStorageUsage)).Methods(http.MethodGet)\n"
        "\tapi.BaseRoutes.Usage.Handle(\"/teams\", api.APISessionRequired(getTeamsUsage)).Methods(http.MethodGet)\n"),
    "server/channels/api4/hosted_customer.go": (
        "\tapi.BaseRoutes.HostedCustomer.Handle(\"/signup_available\", "
        "api.APISessionRequired(handleSignupAvailable)).Methods(http.MethodGet)\n"),
    "server/channels/api4/cloud.go": (
        "\tapi.BaseRoutes.Cloud.Handle(\"/customer\", api.APISessionRequired(getCloudCustomer)).Methods(http.MethodGet)\n"
        "\tapi.BaseRoutes.Cloud.Handle(\"/customer\", api.APISessionRequired(updateCloudCustomer)).Methods(http.MethodPut)\n"
        "\tapi.BaseRoutes.Cloud.Handle(\"/subscription/invoices\", "
        "api.APISessionRequired(getInvoicesForSubscription)).Methods(http.MethodGet)\n"
        "\tapi.BaseRoutes.Cloud.Handle(\"/subscription/invoices/{invoice_id:[_A-Za-z0-9]+}/pdf\", "
        "api.APISessionRequired(getSubscriptionInvoicePDF)).Methods(http.MethodGet)\n"),
    "server/channels/api4/cloud_test.go": "\tapi.BaseRoutes.Cloud.Handle(\"/x\", api.APISessionRequired(ignored)).Methods(http.MethodGet)\n",
}


class EndpointPathTest(unittest.TestCase):
    def setUp(self):
        gc._ENDPOINTS_AT.clear()
        self.addCleanup(gc._ENDPOINTS_AT.clear)
        self.refs = []

        def ls(ref, path):
            self.refs.append(ref)
            return sorted(p for p in ROUTER_V12_1 if p.startswith(path)) if ref == "v12.1.0" else ["server/channels/api4/api.go"]
        self.lookup = gc.endpoint_lookup("v12.1.0", "origin/release-12.2", lambda ref: gc.endpoints_at(
            ref, lambda r, path: ROUTER_V12_1.get(path) if r == "v12.1.0" else API_GO, ls))

    def test_39527s_removed_usage_endpoints_get_their_full_paths(self):
        note = ("Removed the unused /api/v4/usage/posts, /api/v4/usage/storage and /api/v4/usage/teams endpoints.\n"
                "Removed `GET /posts` (`getPostsUsage`) API endpoint.\n"
                "Removed `GET /storage` (`getStorageUsage`) API endpoint.\n"
                "Removed `GET /teams` (`getTeamsUsage`) API endpoint.")
        text, unresolved = gc.resolve_endpoint_lines(note, self.lookup)
        self.assertEqual(text.split("\n")[1:], [
            "Removed ``GET /api/v4/usage/posts`` (``getPostsUsage``) API endpoint.",
            "Removed ``GET /api/v4/usage/storage`` (``getStorageUsage``) API endpoint.",
            "Removed ``GET /api/v4/usage/teams`` (``getTeamsUsage``) API endpoint.",
        ])
        self.assertEqual(unresolved, [])
        self.assertEqual(self.refs, ["v12.1.0"])  # a removed route is looked up where it last was

    def test_39528s_signup_endpoint_and_the_cloud_ones_get_their_full_paths(self):
        note = ("Removed the unused /api/v4/hosted_customer/signup_available endpoint.\n"
                "Removed `GET /signup_available` (`handleSignupAvailable`) API endpoint.\n"
                "Removed `PUT /customer` (`updateCloudCustomer`) API endpoint.\n"
                "Removed `GET /subscription/invoices/{invoice_id:[_A-Za-z0-9]+}/pdf` (`getSubscriptionInvoicePDF`) API endpoint.")
        text, unresolved = gc.resolve_endpoint_lines(note, self.lookup)
        self.assertEqual(text.split("\n")[1:], [
            "Removed ``GET /api/v4/hosted_customer/signup_available`` (``handleSignupAvailable``) API endpoint.",
            "Removed ``PUT /api/v4/cloud/customer`` (``updateCloudCustomer``) API endpoint.",
            "Removed ``GET /api/v4/cloud/subscription/invoices/{invoice_id}/pdf`` (``getSubscriptionInvoicePDF``) API endpoint.",
        ])
        self.assertEqual(unresolved, [])

    def test_an_endpoint_neither_router_has_is_taken_out_and_returned(self):
        note = ("Removed the address endpoint.\n"
                "Removed `PUT /customer/address` (`updateCloudCustomerAddress`) API endpoint.")
        text, unresolved = gc.resolve_endpoint_lines(note, self.lookup)
        self.assertEqual(text, "Removed the address endpoint.")
        self.assertEqual(unresolved, ["Removed PUT /customer/address (updateCloudCustomerAddress)"])
        self.assertEqual(self.refs, ["v12.1.0", "origin/release-12.2"])  # both releases were searched

    def test_a_pathless_line_is_resolved_by_its_handler(self):
        text, _ = gc.resolve_endpoint_lines("Removed `GET /` (`getTeamsUsage`) API endpoint.", self.lookup)
        self.assertEqual(text, "Removed ``GET /api/v4/usage/teams`` (``getTeamsUsage``) API endpoint.")

    def test_without_release_refs_nothing_partial_is_printed(self):
        text, unresolved = gc.resolve_endpoint_lines("Removed `GET /posts` (`getPostsUsage`) API endpoint.",
                                                     gc.endpoint_lookup("", ""))
        self.assertEqual((text, unresolved), ("", ["Removed GET /posts (getPostsUsage)"]))


class OutsideDocsPrsTest(unittest.TestCase):
    MERGED = {
        "mattermost/mattermost#900": {"title": "Docs", "body": "Docs for #39344."},
        "mattermost/mattermost#901": {"title": "Docs", "body": "Docs for https://github.com/mattermost/mattermost/pull/39474"},
        "mattermost/mattermost#902": {"title": "MM-71000 docs", "body": "No link."},
        "mattermost/mattermost#39433": {"title": "In the milestone", "body": "See #39344."},
    }

    def test_only_merged_prs_outside_the_milestone_that_link_a_pr_count(self):
        prs = {"mattermost/mattermost#39344": {}, "mattermost/mattermost#39474": {}, "mattermost/mattermost#39433": {}}
        found = gc.outside_docs_prs(prs, {"mattermost/mattermost#39344", "mattermost/mattermost#39474"}, "2026-10-16T00:00:00Z",
                                    lambda repo, since: self.MERGED)
        self.assertEqual(sorted(found), ["mattermost/mattermost#900", "mattermost/mattermost#901"])
        self.assertTrue(all(info["outside"] for info in found.values()))
        self.assertEqual(gc.outside_docs_prs(prs, {"mattermost/mattermost#39344"}, None, lambda repo, since: self.MERGED), {})

    def test_the_listing_stops_at_prs_updated_before_the_previous_release(self):
        def pr(number, merged, updated):
            return {"number": number, "title": "t", "body": "b", "merged_at": merged, "updated_at": updated}
        pages = {1: [pr(1, "2026-11-01T00:00:00Z", "2026-11-02T00:00:00Z")] + [pr(2, None, "2026-11-01T00:00:00Z")] * 99,
                 2: [pr(3, "2026-10-01T00:00:00Z", "2026-11-01T00:00:00Z"), pr(4, "2026-10-20T00:00:00Z", "2026-10-21T00:00:00Z")]
                    + [pr(5, "2026-09-01T00:00:00Z", "2026-09-02T00:00:00Z")] * 98,
                 3: [pr(6, "2026-11-05T00:00:00Z", "2026-11-05T00:00:00Z")]}
        asked = []

        class Response:
            def __init__(self, items):
                self.items = items

            def raise_for_status(self):
                pass

            def json(self):
                return self.items

        def get(url, params, timeout):
            asked.append(params["page"])
            return Response(pages[params["page"]])
        saved = gc.SESSION.get
        gc.SESSION.get = get
        try:
            found = gc.merged_prs_since("mattermost/mattermost", "2026-10-16T00:00:00+00:00")
        finally:
            gc.SESSION.get = saved
        self.assertEqual(sorted(found), ["mattermost/mattermost#1", "mattermost/mattermost#4"])  # #3 merged before
        self.assertEqual(asked, [1, 2])  # page 2 ends before the previous release: page 3 isn't read

    def test_the_search_starts_at_the_previous_release_branchs_cut(self):
        asked = []

        class Response:
            def __init__(self, status, data):
                self.status, self.data = status, data

            def raise_for_status(self):
                if self.status >= 400:
                    raise gc.requests.HTTPError(f"HTTP {self.status}")

            def json(self):
                return self.data

        def get(url, params, timeout):
            asked.append(url)
            if url.endswith("master...release-12.1"):
                return Response(200, {"merge_base_commit": {"commit": {"committer": {"date": "2026-10-16T09:18:58Z"}}}})
            return Response(404, {})
        saved = gc.SESSION.get
        gc.SESSION.get = get
        try:
            # The tag and the branch name the same release; v12.1's cut is when v12.2's work began.
            self.assertEqual(gc.release_branch_cut("v12.1.0"), "2026-10-16T09:18:58Z")
            self.assertEqual(gc.release_branch_cut("origin/release-12.1"), "2026-10-16T09:18:58Z")
            self.assertIsNone(gc.release_branch_cut("v12.0.0"))  # no such branch here: not checked
            self.assertIsNone(gc.release_branch_cut(""))
        finally:
            gc.SESSION.get = saved
        self.assertEqual(asked, ["https://api.github.com/repos/mattermost/mattermost/compare/master...release-12.1"] * 2
                         + ["https://api.github.com/repos/mattermost/mattermost/compare/master...release-12.0"])

    def test_a_docs_pr_outside_the_milestone_counts_only_by_its_link(self):
        prs = {"mattermost/mattermost#1": {"title": "MM-5 feature", "head_ref": "MM-5-feature", "body": ""},
               "mattermost/mattermost#900": {"title": "MM-5 docs", "head_ref": "MM-5-docs", "body": "", "outside": True}}
        files = {"mattermost/mattermost#900": [{"filename": "docs/main/a.mdx", "status": "added", "patch": "+# A\n"}]}
        read = {"docs/main/a.mdx": "---\ntitle: A\n---\n# A\n"}.get
        self.assertEqual(gc.changelog_release.docs_link("mattermost/mattermost#1", prs, lambda s: files.get(s, []), read), {})
        prs["mattermost/mattermost#900"]["body"] = "Docs for #1."
        found = gc.changelog_release.docs_link("mattermost/mattermost#1", prs, lambda s: files.get(s, []), read)
        self.assertEqual(found["url"], "https://docs.mattermost.com/a")
        self.assertIn("(outside the milestone)", found["basis"])


class TidyGeneratedTest(unittest.TestCase):
    def test_the_schema_summary_names_the_release(self):
        text = " - The following schema changes are included in the VERSION release. No database downtime is expected.\n"
        self.assertEqual(gc.fill_version(text, "v12.2"),
                         " - The following schema changes are included in the v12.2 release. No database downtime is expected.\n")

    def test_added_is_not_put_in_front_of_a_note_with_its_own_verb(self):
        text = (" - Added ``GET /api/v4/posts/{post_id}/thread`` with ``updatesOnly=true`` and ``direction=down`` now includes "
                "replies deleted since ``fromUpdateAt``. [[N4]]\n"
                " - Added a setting, which now defaults to on. [[N5]]\n")
        self.assertEqual(gc.drop_added_before_verb(text).split("\n")[:2], [
            " - ``GET /api/v4/posts/{post_id}/thread`` with ``updatesOnly=true`` and ``direction=down`` now includes "
            "replies deleted since ``fromUpdateAt``. [[N4]]",
            " - Added a setting, which now defaults to on. [[N5]]",
        ])

    def test_migration_numbers_stay_in_database_schema_changes(self):
        text = ("### Upgrade Impact\n\n#### Database Schema Changes\n"
                " - The following schema changes are included in the v12.2 release.\n"
                "   - Added ``number`` to the ``property_field_type`` enum (migration 000238). [[N1]]\n\n"
                "### Improvements\n\n#### Administration\n"
                " - Added the number property field type (migration 000238). [[N2]]\n"
                " - Added the checkbox property field type in migration ``000239_add_checkbox_to_property_field_type``. [[N3]]\n")
        out = gc.strip_migration_numbers(text)
        self.assertIn("enum (migration 000238). [[N1]]", out)
        self.assertIn(" - Added the number property field type. [[N2]]\n", out)
        self.assertIn(" - Added the checkbox property field type. [[N3]]\n", out)

    def test_a_docs_page_is_linked_from_its_bullet_in_any_section(self):
        # v12.2 dry run: #39344, #39433 and #39474 had pages, but "no bullet links it".
        redis = "https://docs.mattermost.com/deployment-guide/scale/redis#secure-redis-connections-with-tls"
        preauth = "https://docs.mattermost.com/developers/integrate/plugins/components/webapp#loading-before-login-with-pre_auth"
        text = ("#### config.json\n - **Changes to All plans:**\n   - Added ``CacheSettings.RedisTLS``. [[N1]]\n"
                "#### Compatibility\n - Unauthenticated users now get only pre-auth plugin manifests. [[N2]]\n"
                "### Improvements\n#### Administration\n - Added TLS for [Redis]("
                + redis + ") on the cluster. [[N3]]\n - Added Redis TLS again. [[N1]]\n")
        docs = {"N1": (redis, "Redis"), "N2": (preauth, "Webapp components"), "N3": (redis, "Redis")}
        out = gc.link_docs_pages(text, docs)
        self.assertIn(f"   - Added ``CacheSettings.RedisTLS``. [[N1]]\n", out)  # the page is linked already, once
        self.assertIn(f" - Unauthenticated users now get only pre-auth plugin manifests. See the [Webapp components]({preauth}) "
                      "documentation for details. [[N2]]\n", out)
        self.assertEqual(out.count(preauth), 1)
        linked = gc.link_docs_pages("#### config.json\n - **Changes to All plans:**\n   - Added ``RedisTLS``. [[N1]]\n",
                                    {"N1": (redis, "Redis")})
        self.assertIn(f"   - Added ``RedisTLS``. See the [Redis]({redis}) documentation for details. [[N1]]", linked)

    def test_added_stays_on_a_sentence_whose_now_belongs_to_another_clause(self):
        text = (" - Added TLS so the cluster now uses encryption. [[N1]]\n"
                " - Added ``RedisTLS``, so Redis now uses TLS. [[N2]]\n"
                " - Added a setting the cluster now reads. [[N3]]\n")
        self.assertEqual(gc.drop_added_before_verb(text), text)

    def test_a_bullet_whose_subject_is_the_migration_keeps_it(self):
        text = "### Improvements\n#### Administration\n - Reverted migration 000238. [[N1]]\n"
        self.assertEqual(gc.strip_migration_numbers(text), text)

    def test_a_page_whose_url_is_a_prefix_of_a_linked_one_is_still_linked(self):
        tls = "https://docs.mattermost.com/deployment-guide/scale/redis-tls"
        redis = "https://docs.mattermost.com/deployment-guide/scale/redis"
        text = f" - Added [TLS]({tls}). [[N1]]\n - Added Redis caching. [[N2]]\n"
        out = gc.link_docs_pages(text, {"N2": (redis, "Redis")})
        self.assertIn(f" - Added Redis caching. See the [Redis]({redis}) documentation for details. [[N2]]", out)
        self.assertEqual(gc.link_docs_pages(text, {"N2": (redis, "Redis")}, already=f"[Redis]({redis}#setup)"), text)

    def test_the_inserted_page_title_is_mdx_safe(self):
        url = "https://docs.mattermost.com/x"
        out = gc.link_docs_pages(" - Added it. [[N1]]\n", {"N1": (url, "Use {feature} with <Tag> [beta]")})
        self.assertIn(f"See the [Use \\{{feature}} with \\<Tag> \\[beta\\]]({url}) documentation", out)

    def test_the_prompt_places_behaviour_changing_dependency_swaps_and_keeps_verbs(self):
        # Model-level rules: the v12.2 dry run put the go-crypto swap outside Compatibility and
        # wrote "Added ``GET .../thread`` ... now includes".
        self.assertIn("A note that replaces or upgrades a library and also says what now behaves differently", gc.SYSTEM_PROMPT)
        self.assertIn("goes under `#### Important Upgrade Notes`", gc.SYSTEM_PROMPT)
        self.assertIn('never put "Added" in front of it', gc.SYSTEM_PROMPT)
        self.assertIn("Never write a migration number", gc.SYSTEM_PROMPT)


class RetryFilterTest(unittest.TestCase):
    def test_star_and_plus_bullets_for_other_notes_are_dropped(self):
        text = "### Bug Fixes\n* Repeated star bullet. [[N1]]\n + Repeated plus bullet. [[N1]]\n - Wanted. [[N2]]\n"
        kept = gc.keep_requested_bullets(gc.normalize_formatting(text), {"N2"})
        self.assertNotIn("Repeated", kept)
        self.assertIn("Wanted.", kept)


class GeneratedTextCleanupTest(unittest.TestCase):
    def test_a_link_is_kept_only_on_a_bullet_that_names_its_pr(self):
        sources = {"N1": "r#1", "N2": "r#2"}
        urls = {"https://docs.mattermost.com/a#x": {"r#1"}}
        text = " - Added [a](https://docs.mattermost.com/a#x). [[N1]]\n - Extended [a](https://docs.mattermost.com/a). [[N2]]\n" \
               " - See [other](https://example.com). [[N2]]\n"
        cleaned = gc.drop_misplaced_doc_links(text, urls, sources)
        self.assertEqual(cleaned.split("\n")[0], " - Added [a](https://docs.mattermost.com/a#x). [[N1]]")
        self.assertEqual(cleaned.split("\n")[1], " - Extended a. [[N2]]")
        self.assertIn("[other](https://example.com)", cleaned)

    def test_the_first_placement_of_a_note_wins(self):
        text = "### A\n - One. [[N1]]\n### B\n - One again. [[N1]]\n - Two. [[N2]]\n### Go Version\n - Go. [[N3]]\n"
        cleaned = gc.drop_repeated_notes(text)
        self.assertNotIn("One again", cleaned)
        self.assertIn("Two.", cleaned)
        self.assertEqual(cleaned.count("[[N1]]"), 1)


class GoRestatedTest(unittest.TestCase):
    def test_a_note_restates_the_go_version_only_when_it_says_nothing_more(self):
        for note in ("Updated the Go runtime from 1.27.3 to 1.27.4.", "Upgraded Go runtime to 1.26.3.",
                     "Go runtime updated from 1.26.4 to 1.26.7.", "Bumped Go version to v1.27.5", "Upgraded to Golang 1.27."):
            self.assertTrue(gc.go_restated(note), note)
        for note in ("Updated the Go runtime to 1.27.4. TLS 1.0 connections are now rejected.",
                     "Updated the Go runtime.", "Upgraded the AWS SDK to 1.27.4.",
                     "Updated go-crypto to v0.5.0."):
            self.assertFalse(gc.go_restated(note), note)


class MigrationRestatedTest(unittest.TestCase):
    MIGRATIONS = ["000238_add_number_to_property_field_type"]

    def test_a_note_that_only_names_the_migration_is_restating_it(self):
        self.assertEqual(gc.migration_restated("Added migration 000238.", self.MIGRATIONS), self.MIGRATIONS[0])
        self.assertEqual(gc.migration_restated("Added the 000238_add_number_to_property_field_type migration.", self.MIGRATIONS),
                         self.MIGRATIONS[0])

    def test_a_note_saying_no_more_than_the_migration_name_is_restating_it(self):
        # v12.2 dry run: #39459 and #39460 repeated their Database Schema Changes bullets under Administration.
        self.assertEqual(gc.migration_restated("Added the number property field type (migration 000238).", self.MIGRATIONS),
                         self.MIGRATIONS[0])
        self.assertEqual(gc.migration_restated("Added the checkbox property field type (migration 000239).",
                                               ["000239_add_checkbox_to_property_field_type"]),
                         "000239_add_checkbox_to_property_field_type")

    def test_a_note_that_says_what_the_change_is_for_is_kept(self):
        self.assertIsNone(gc.migration_restated(
            "Added the number property field type, so boards can sort cards by estimate (migration 000238).", self.MIGRATIONS))
        self.assertIsNone(gc.migration_restated("Added migration 000239.", self.MIGRATIONS))


class GoVersionPruneTest(unittest.TestCase):
    def test_a_note_only_under_go_version_is_dropped_even_when_its_pr_has_another_bullet(self):
        notes = [{"id": "N1", "source": "mattermost/mattermost#1", "text": "a"},
                 {"id": "N2", "source": "mattermost/mattermost#1", "text": "b"}]
        sources = {n["id"]: n["source"] for n in notes}
        gc.polish_with_ai, saved = (lambda n: ("### Bug Fixes\n - Fixed it. [[N1]]\n### Go Version\n - Go bump. [[N2]]\n", True)), gc.polish_with_ai
        try:
            _, items, referenced, _ = gc.render_fragment(notes, sources)
        finally:
            gc.polish_with_ai = saved
        self.assertEqual(referenced, {"N1"})
        self.assertEqual([item["section"] for item in items], ["Bug Fixes"])
        self.assertEqual([n["id"] for n in gc.dropped_notes(notes, referenced)], ["N2"])


class ReviewFixesTest(unittest.TestCase):
    """The v12.2 review's layout fixes."""

    def test_should_move_a_bullet_mainly_about_mmctl_into_its_subsection(self):
        text = (
            "### Improvements\nSee BLOG_POST_LINK on the highlights in our latest release.\n\n"
            "#### Administration\n"
            " - Added a Re-run checks button to the System Console Site health page and an ``mmctl health run`` command. [[N1]]\n"
            " - Added the ``--plugin`` flag to ``mmctl logs``. [[N2]]\n"
            " - Added ``mmctl plugin keys`` commands to manage plugin signature keys. [[N3]]\n"
        )
        moved = gc.move_mmctl_bullets(text)
        admin, mmctl = moved.split("#### mmctl\n")
        self.assertIn("[[N1]]", admin)
        self.assertNotIn("[[N2]]", admin)
        self.assertEqual([line[-6:] for line in mmctl.strip().splitlines()], ["[[N2]]", "[[N3]]"])

    def test_should_take_code_formatting_off_plain_words_only(self):
        text = "Added ``Site Health`` checks to the ``System Console`` and ``mmctl health run`` to ``ServiceSettings.SiteURL``."
        self.assertEqual(gc.unwrap_plain_words(text),
                         "Added Site Health checks to the System Console and ``mmctl health run`` to ``ServiceSettings.SiteURL``.")

    def test_should_end_upgrade_impact_with_the_important_block(self):
        text = "### Upgrade Impact\n\n#### config.json\n - x\n\n### Improvements\n - y\n"
        out = gc.add_important_block(text, "v12.1")
        self.assertIn(" - x\n\n<Important>\n\nIf you upgrade from a release earlier than v12.1, please read", out)
        self.assertIn("</Important>\n\n### Improvements", out)
        self.assertEqual(gc.add_important_block(out, "v12.1"), out)
        self.assertTrue(gc.add_important_block("### Bug Fixes\n - z\n", "v12.1").startswith("### Upgrade Impact\n\n<Important>"))
        self.assertEqual(gc.previous_release("v12.2.0", "origin/release-12.1"), "v12.1")
        self.assertEqual(gc.previous_release("v13.0.0"), "v12")

    def test_should_keep_plugin_and_benchmark_bullets_first_on_a_later_run(self):
        entry = (
            "## Release v12.2 - x\n\n### Improvements\n#### User Interface\n"
            " - Pre-packaged Calls plugin version v1.\n - A feature.\n\n"
            "#### Performance\n - Faster logs.\n\n### Bug Fixes\n - Fixed.\n"
        )
        fragment = ("### Improvements\n#### User Interface\n - Pre-packaged Jira plugin version v5.\n - Another feature.\n"
                    "#### Performance\n - Benchmarking test results showed no significant difference.\n")
        merged = gc.merge_into_entry(entry, "v12.2", fragment)
        ui = merged.split("#### User Interface\n", 1)[1].split("\n\n", 1)[0].splitlines()
        self.assertEqual(ui, [" - Pre-packaged Calls plugin version v1.", " - Pre-packaged Jira plugin version v5.",
                              " - A feature.", " - Another feature."])
        performance = merged.split("#### Performance\n", 1)[1].split("\n\n", 1)[0].splitlines()
        self.assertEqual(performance[0], " - Benchmarking test results showed no significant difference.")

    def test_should_read_the_plan_a_label_names_old_or_new(self):
        self.assertEqual([gc._plan_of(f" - {label}") for label in gc.changelog_facts.PLAN_LABELS.values()],
                         list(gc.changelog_facts.PLANS))
        self.assertEqual(gc._plan_of(" - **Changes to Enterprise Plans:**"), "Enterprise")
        self.assertEqual(gc._plan_of(" - **Changes to all plans:**"), "All")

    def test_should_add_settings_under_an_existing_label_written_the_old_way(self):
        entry = ("## Release v12.2 - x\n\n### Upgrade Impact\n\n#### config.json\nNew setting options.\n"
                 " - **Changes to Enterprise Plans:**\n   - Existing Redis setting.\n"
                 " - **Changes to All Plans:**\n   - Existing setting.\n\n### Bug Fixes\n - Fixed.\n")
        fragment = ("### Upgrade Impact\n#### config.json\n"
                    " - **Changes to Enterprise Advanced plan:**\n   - New advanced setting.\n"
                    " - **Changes to Enterprise and Enterprise Advanced plans:**\n   - New enterprise setting.\n")
        merged = gc.merge_into_entry(entry, "v12.2", fragment)
        config = merged.split("#### config.json\n", 1)[1].split("\n\n", 1)[0].splitlines()
        self.assertEqual(config[1:], [
            " - **Changes to Enterprise Advanced plan:**", "   - New advanced setting.",
            " - **Changes to Enterprise Plans:**", "   - Existing Redis setting.", "   - New enterprise setting.",
            " - **Changes to All Plans:**", "   - Existing setting.",
        ])

    def test_should_collapse_blank_lines_in_the_entry_only(self):
        content = "## Release v12.2 - x\n\n\n\n - a\n\n\n## Release v12.1 - y\n\n\n - b\n"
        self.assertEqual(gc.collapse_entry_blank_lines(content, "v12.2"),
                         "## Release v12.2 - x\n\n - a\n\n## Release v12.1 - y\n\n\n - b\n")


class PrepareFactsTest(unittest.TestCase):
    def test_should_not_place_a_fact_again_that_a_developer_already_wrote(self):
        import test_changelog_facts as fx
        show = fx.repo({"a": fx.V12_1, "b": fx.V12_2})
        place, rows = gc.prepare_facts([], "Allowed 0 for ``TeamSettings.MaxUsersPerTeam``, now the default.", "a", "b",
                                       show=show, plan_of=lambda fact: ("All", "test"))
        self.assertNotIn("TeamSettings.MaxUsersPerTeam", [fact["ident"] for fact in place])
        _, noted, _ = gc.changelog_facts.parse_checker_lines("Added ``CacheSettings.RedisEnableTLS`` configuration setting.", "x#1")
        place_noted, _ = gc.prepare_facts(noted, "", "a", "b", show=show, plan_of=lambda fact: ("All", "test"))
        self.assertIn("The default value is ``false``.", gc.changelog_facts.bullet(place_noted[0]))
        self.assertIn("CacheSettings.RedisEnableTLS", [fact["ident"] for fact in place])
        self.assertEqual([(row["ident"], row["placed"], row["basis"]) for row in rows],
                         [("TeamSettings.MaxUsersPerTeam", "stated in a release note's text", "code")])

    def test_should_not_let_a_rejected_checker_line_hide_the_real_change(self):
        import test_changelog_facts as fx
        show = fx.repo({"a": fx.V12_1, "b": fx.V12_2})
        _, wrong, _ = gc.changelog_facts.parse_checker_lines(
            "Removed ``CacheSettings.RedisEnableTLS`` configuration setting.\n"
            "Changed the default value of ``TeamSettings.MaxUsersPerTeam`` from ``50`` to ``100``.", "x#1")
        place, rows = gc.prepare_facts(wrong, "", "a", "b", show=show, plan_of=lambda fact: ("All", "test"))
        placed = {(fact["ident"], fact["verb"], fact["source"]) for fact in place}
        self.assertIn(("CacheSettings.RedisEnableTLS", "Added", "config:CacheSettings.RedisEnableTLS@added"), placed)
        self.assertIn(("TeamSettings.MaxUsersPerTeam", "Changed", "config-default:TeamSettings.MaxUsersPerTeam@0"), placed)
        self.assertEqual(sorted(row["ident"] for row in rows if row["detail"].startswith("not placed")),
                         ["CacheSettings.RedisEnableTLS", "TeamSettings.MaxUsersPerTeam"])

    def test_should_not_add_a_second_minimum_for_a_product_already_given_one(self):
        import test_changelog_facts as fx
        show = fx.repo({"a": {**fx.V12_1, fx.cf.SERVER_I18N_PATH: fx.i18n("150", "150")},
                        "b": {**fx.V12_2, fx.cf.SERVER_I18N_PATH: fx.i18n("157", "156")}})
        place, rows = gc.prepare_facts([], "", "a", "b", entry_text="Updated minimum Chrome versions to 156+.",
                                       included={"min-version:Chrome@156"}, show=show, plan_of=lambda fact: ("All", "t"))
        self.assertNotIn("Chrome", [fact["ident"] for fact in place if fact["kind"] == "min_version"])
        self.assertIn("Edge", [fact["ident"] for fact in place if fact["kind"] == "min_version"])
        chrome = next(row for row in rows if row["ident"] == "Chrome")
        self.assertIn("already gives Chrome 156+", chrome["detail"])
        self.assertIn("now requires 157+", chrome["detail"])

    def test_should_not_place_an_endpoint_line_the_previous_router_already_had(self):
        import test_changelog_facts as fx
        line = "Added ``POST /api/v4/logs/query`` (``queryLogs``) API endpoint."
        _, facts, _ = gc.changelog_facts.parse_checker_lines(line, "mattermost/mattermost#39646")
        routes = {"a": {("/api/v4/logs/query", "queryLogs", "POST")}, "b": {("/api/v4/logs/query", "queryLogs", "POST")}}
        place, rows = gc.prepare_facts(facts, "", "a", "b", show=fx.repo({"a": fx.V12_1, "b": fx.V12_1}),
                                       endpoints=routes.get)
        self.assertEqual(place, [])
        self.assertIn("already in the previous release's router", rows[0]["detail"])


PLUGIN_CALLS = " - Pre-packaged Calls plugin version [v1.12.7](https://github.com/mattermost/mattermost-plugin-calls/releases/tag/v1.12.7)."
PLUGIN_JIRA = " - Pre-packaged Jira plugin version [v5.1.0](https://github.com/mattermost/mattermost-plugin-jira/releases/tag/v5.1.0)."
PLUGIN_BOARDS = " - Pre-packaged Boards plugin version [v9.2.0](https://github.com/mattermost/mattermost-plugin-boards/releases/tag/v9.2.0)."


def ui_entry(*bullets: str) -> str:
    return ("## Release v12.2 - Feature Release\n\n**Release day: TBD**\n\n### Improvements\nSee [this blog post](x) on the "
            "highlights.\n\n#### User Interface\n" + "\n".join(bullets) + "\n\n#### Administration\n - Added a setting.\n\n"
            "## Release v12.1 - Feature Release\n\n#### User Interface\n - Old.\n")


def ui_bullets(content: str) -> list[str]:
    part = content[content.index("#### User Interface"):content.index("#### Administration")]
    return [line for line in part.split("\n") if line.startswith(" - ")]


class PluginPlacementTest(unittest.TestCase):
    """Pre-packaged plugin bullets lead the User Interface section, on every run."""

    def merge(self, entry: str, *bullets: str) -> str:
        return gc.merge_into_entry(entry, "v12.2", "### Improvements\n\n#### User Interface\n" + "\n".join(bullets) + "\n")

    def test_the_one_test_for_a_plugin_change(self):
        self.assertTrue(gc.is_plugin_change(PLUGIN_CALLS))
        self.assertTrue(gc.is_plugin_change("Reviewer wording.", ["plugin:mattermost-plugin-calls@v1.12.7"]))
        for text in (" - Added the plugin marketplace filter.", " - Updated the Calls plugin settings page."):
            self.assertFalse(gc.is_plugin_change(text), text)

    def test_a_new_plugin_bullet_goes_after_the_last_plugin_bullet_at_the_top(self):
        entry = ui_entry(PLUGIN_CALLS, PLUGIN_JIRA, " - Added a page.", " - Redesigned the logs page.")
        self.assertEqual(ui_bullets(self.merge(entry, PLUGIN_BOARDS)),
                         [PLUGIN_CALLS, PLUGIN_JIRA, PLUGIN_BOARDS, " - Added a page.", " - Redesigned the logs page."])

    def test_a_new_plugin_bullet_goes_first_when_there_are_none(self):
        entry = ui_entry(" - Added a page.", " - Redesigned the logs page.")
        self.assertEqual(ui_bullets(self.merge(entry, PLUGIN_BOARDS)),
                         [PLUGIN_BOARDS, " - Added a page.", " - Redesigned the logs page."])

    def test_plugin_bullets_left_low_don_t_pull_a_new_one_down(self):
        entry = ui_entry(" - Added a page.", PLUGIN_CALLS)  # a person's order, left alone
        self.assertEqual(ui_bullets(self.merge(entry, PLUGIN_JIRA)), [PLUGIN_JIRA, " - Added a page.", PLUGIN_CALLS])

    def test_a_plugin_removal_bullet_also_leads(self):
        removed = " - Removed the pre-packaged ServiceNow plugin; it is no longer included with the server."
        entry = ui_entry(PLUGIN_CALLS, " - Added a page.")
        self.assertEqual(ui_bullets(self.merge(entry, removed)), [PLUGIN_CALLS, removed, " - Added a page."])

    def test_a_plugin_bullet_stays_under_an_empty_user_interface_heading(self):
        entry = ("## Release v12.2 - Feature Release\n\n### Improvements\n\n#### User Interface\n"
                 "#### Administration\n - Added a setting.\n")
        merged = self.merge(entry, PLUGIN_CALLS)
        self.assertIn(f"#### User Interface\n{PLUGIN_CALLS}\n#### Administration\n - Added a setting.", merged)

    def test_model_wording_of_a_plugin_bullet_is_put_back_so_update_mode_places_it(self):
        notes = [{"id": "N1", "source": "plugin:mattermost-plugin-jira@v5.1.0", "text": PLUGIN_JIRA.strip()[2:]},
                 {"id": "N2", "source": "mattermost/mattermost#7", "text": "Added a page."}]
        text = ("### Improvements\n\n#### User Interface\n - Added a page. [[N2]]\n"
                " - Updated the Jira integration to v5.1.0. [[N1]]\n - Added a page and Jira v5.1.0. [[N1, N2]]\n")
        fixed = gc.canonical_plugin_bullets(text, notes)
        self.assertEqual(fixed.split("\n")[3:6], [" - Added a page. [[N2]]", f"{PLUGIN_JIRA} [[N1]]",
                                                  " - Added a page and Jira v5.1.0. [[N1, N2]]"])
        # Without its marker (update mode's fragment), the text alone puts it first.
        stripped = gc._SOURCE_MARKER_RE.sub("", fixed)
        merged = self.merge(ui_entry(" - Added a setting page."), *[l for l in stripped.split("\n")[3:5]])
        self.assertEqual(ui_bullets(merged), [PLUGIN_JIRA, " - Added a setting page.", " - Added a page."])

    def test_a_new_other_bullet_still_goes_at_the_end(self):
        entry = ui_entry(PLUGIN_CALLS, " - Added a page.")
        self.assertEqual(ui_bullets(self.merge(entry, " - Added a quote button.", PLUGIN_JIRA)),
                         [PLUGIN_CALLS, PLUGIN_JIRA, " - Added a page.", " - Added a quote button."])

    def test_other_sections_are_not_touched(self):
        entry = ui_entry(" - Added a page.").replace("#### Administration\n - Added a setting.",
                                                     "#### Administration\n - Added a setting.\n" + PLUGIN_BOARDS)
        self.assertEqual(gc.lift_plugin_bullets(entry, "v12.2"), (entry, 0))
        merged = gc.merge_into_entry(entry, "v12.2", "### Improvements\n\n#### Administration\n" + PLUGIN_JIRA + "\n")
        self.assertTrue(merged.index(PLUGIN_JIRA) > merged.index(PLUGIN_BOARDS))

    def test_the_first_run_puts_every_plugin_bullet_at_the_top(self):
        text = ("### Improvements\nSee BLOG_POST_LINK on the highlights.\n\n#### User Interface\n - Added a page. [[N1]]\n"
                " - Pre-packaged Calls plugin version [v1.12.7](https://x). [[N2]]\n - Redesigned logs. [[N3]]\n"
                " - Reviewer-style plugin wording. [[N4]]\n\n#### Administration\n - Added a setting. [[N5]]\n")
        out = gc.plugins_first(text, {"N1": "mattermost/mattermost#1", "N2": "plugin:mattermost-plugin-calls@v1.12.7",
                                      "N3": "mattermost/mattermost#3", "N4": "plugin:mattermost-plugin-jira@v5.1.0",
                                      "N5": "mattermost/mattermost#5"})
        self.assertIn("#### User Interface\n - Pre-packaged Calls plugin version [v1.12.7](https://x). [[N2]]\n"
                      " - Reviewer-style plugin wording. [[N4]]\n - Added a page. [[N1]]\n - Redesigned logs. [[N3]]\n\n"
                      "#### Administration\n - Added a setting. [[N5]]\n", out)

    def test_plugin_bullets_an_earlier_run_left_at_the_bottom(self):
        entry = ui_entry(" - Added a page.", PLUGIN_CALLS, " - Redesigned the logs page.", PLUGIN_JIRA)
        lifted, moved = gc.lift_plugin_bullets(entry, "v12.2")
        self.assertEqual(moved, 2)
        self.assertEqual(ui_bullets(lifted), [PLUGIN_CALLS, PLUGIN_JIRA, " - Added a page.", " - Redesigned the logs page."])
        self.assertEqual(lifted[lifted.index("## Release v12.1"):], entry[entry.index("## Release v12.1"):])

    def test_only_when_no_person_has_edited_it_since_the_bot(self):
        bot = "changelog-bot@example.com"
        self.assertFalse(gc.edited_by_a_person("c.mdx", bot, log=lambda path: "Changelog-Bot@example.com"))
        self.assertTrue(gc.edited_by_a_person("c.mdx", bot, log=lambda path: "amy@example.com"))
        self.assertTrue(gc.edited_by_a_person("c.mdx", "", log=lambda path: bot))  # unknown bot: leave it
        self.assertTrue(gc.edited_by_a_person("c.mdx", bot, log=lambda path: ""))  # no history: leave it


if __name__ == "__main__":
    unittest.main()
