#!/usr/bin/env python3
"""Regression tests for check_config_changes_ci.py git history filtering."""

import os
import shutil
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import check_config_changes_ci as checker

_HANDLE = (
    'package api4\n\n'
    'func Init() {\n'
    '\tr.Handle("/api/v4/foo", r.APIHandler(getFoo)).Methods("GET")\n'
    '}\n'
)

_HANDLE_BAR = (
    'package api4\n\n'
    'func Init() {\n'
    '\tr.Handle("/api/v4/bar", r.APIHandler(getBar)).Methods("POST")\n'
    '}\n'
)


def _git(repo: str, *args: str) -> str:
    result = subprocess.run(
        ["git", "-C", repo, *args],
        capture_output=True,
        text=True,
        check=True,
    )
    return result.stdout.strip()


def _write(repo: str, relpath: str, contents: str) -> None:
    path = os.path.join(repo, relpath)
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w", encoding="utf-8") as fh:
        fh.write(contents)


class UniqueCommitFilterTest(unittest.TestCase):
    def setUp(self):
        self.tmpdir = tempfile.mkdtemp()
        self.old_cwd = os.getcwd()
        os.chdir(self.tmpdir)
        _git(self.tmpdir, "init", "-b", "master")
        _git(self.tmpdir, "config", "user.email", "test@example.com")
        _git(self.tmpdir, "config", "user.name", "Test")
        checker.DEFAULT_BRANCH = "master"
        checker.reset_git_caches()

    def tearDown(self):
        os.chdir(self.old_cwd)
        shutil.rmtree(self.tmpdir)
        checker.reset_git_caches()

    def _commit(self, message: str) -> str:
        _git(self.tmpdir, "add", "-A")
        _git(self.tmpdir, "commit", "-m", message)
        return _git(self.tmpdir, "rev-parse", "HEAD")

    def _point_checker(self, base: str, head: str, base_ref: str = "") -> None:
        checker.BASE_SHA = base
        checker.BASE_REF = base_ref
        checker.HEAD_SHA = head
        checker.DEFAULT_BRANCH = "master"
        checker.reset_git_caches()

    def test_retargeted_base_does_not_attribute_default_branch_api_files(self):
        """PR #38944: GitHub base moved onto an older branch; head already had master.

        A three-dot diff against that base includes every watched file master
        gained since the older branch diverged — including real API files, not
        only tests. Unique commits vs master must drop those.
        """
        _write(self.tmpdir, "README", "start\n")
        self._commit("root")

        _git(self.tmpdir, "checkout", "-b", "docs-branch")
        _write(self.tmpdir, "docs/note.md", "docs\n")
        docs_tip = self._commit("docs only")

        _git(self.tmpdir, "checkout", "master")
        _write(self.tmpdir, "server/channels/api4/post.go", _HANDLE)
        _write(self.tmpdir, "server/channels/api4/post_test.go", "package api4\n")
        _write(self.tmpdir, "server/public/model/config.go", "package model\n\ntype Config struct {\n\tEnableFoo bool\n}\n")
        self._commit("master adds API and config")

        _git(self.tmpdir, "checkout", "-b", "feature")
        _write(self.tmpdir, "webapp/i18n/da.json", "{}\n")
        head = self._commit("restore locales")

        self._point_checker(docs_tip, head)

        self.assertEqual(checker.files_changed_in_unique_commits(), [])
        self.assertEqual(checker.get_full_patch(), "")

        # Sanity: the naive three-dot vs the retargeted base still sees master's files.
        naive = _git(self.tmpdir, "diff", "--name-only", f"{docs_tip}...{head}")
        self.assertIn("server/channels/api4/post.go", naive)
        self.assertIn("server/public/model/config.go", naive)

    def test_real_api_change_on_feature_branch_is_still_reported(self):
        _write(self.tmpdir, "server/channels/api4/post.go", "package api4\n")
        base = self._commit("base")

        _git(self.tmpdir, "checkout", "-b", "feature")
        _write(self.tmpdir, "server/channels/api4/post.go", _HANDLE)
        head = self._commit("add GET /foo")

        self._point_checker(base, head)
        patches = checker.split_patch_by_file(checker.get_full_patch())
        result = checker.check_api(patches)

        self.assertTrue(result.has_findings())
        self.assertTrue(any("/api/v4/foo" in item for item in result.additions))

    def test_new_and_removed_api_test_files_are_not_reported(self):
        _write(self.tmpdir, "server/channels/api4/old_test.go", "package api4\n")
        base = self._commit("base")

        _git(self.tmpdir, "checkout", "-b", "feature")
        _git(self.tmpdir, "rm", "-q", "server/channels/api4/old_test.go")
        _write(self.tmpdir, "server/channels/api4/new_test.go", _HANDLE)
        _write(self.tmpdir, "server/channels/api4/new.go", _HANDLE)
        head = self._commit("add and remove API files")

        self._point_checker(base, head)
        result = checker.check_api(checker.split_patch_by_file(checker.get_full_patch()))

        self.assertEqual(result.changes, ["🆕 New API file: `new.go`"])

    def test_cherry_pick_onto_release_branch_is_still_reported(self):
        _write(self.tmpdir, "server/channels/api4/post.go", "package api4\n")
        _write(self.tmpdir, "README", "start\n")
        self._commit("root")

        _git(self.tmpdir, "checkout", "-b", "release-12.0")
        # A distinct parent so the cherry-pick cannot reuse master_api's SHA
        # (same parent/tree/message/author in the same second).
        _write(self.tmpdir, "RELEASE", "12.0\n")
        self._commit("release-only commit")
        release = _git(self.tmpdir, "rev-parse", "HEAD")

        _git(self.tmpdir, "checkout", "master")
        _write(self.tmpdir, "server/channels/api4/post.go", _HANDLE)
        master_api = self._commit("add GET /foo on master")

        _git(self.tmpdir, "checkout", "release-12.0")
        _git(self.tmpdir, "cherry-pick", master_api)
        head = _git(self.tmpdir, "rev-parse", "HEAD")
        self.assertNotEqual(head, master_api)

        self._point_checker(release, head)
        patches = checker.split_patch_by_file(checker.get_full_patch())
        result = checker.check_api(patches)

        self.assertTrue(result.has_findings())
        self.assertTrue(any("/api/v4/foo" in item for item in result.additions))

    def test_retarget_plus_real_pr_api_change_only_reports_the_pr(self):
        """If the PR also changes api4, snapshots must not include master's extras."""
        _write(self.tmpdir, "README", "start\n")
        self._commit("root")

        _git(self.tmpdir, "checkout", "-b", "docs-branch")
        _write(self.tmpdir, "docs/note.md", "docs\n")
        docs_tip = self._commit("docs only")

        _git(self.tmpdir, "checkout", "master")
        _write(self.tmpdir, "server/channels/api4/post.go", _HANDLE)
        self._commit("master adds GET /foo")

        _git(self.tmpdir, "checkout", "-b", "feature")
        _write(self.tmpdir, "server/channels/api4/bar.go", _HANDLE_BAR)
        head = self._commit("PR adds POST /bar")

        self._point_checker(docs_tip, head)
        self.assertEqual(
            checker.files_changed_in_unique_commits(),
            ["server/channels/api4/bar.go"],
        )
        patches = checker.split_patch_by_file(checker.get_full_patch())
        result = checker.check_api(patches)
        self.assertTrue(any("/api/v4/bar" in item for item in result.additions))
        self.assertFalse(any("/api/v4/foo" in item for item in result.additions))

    def test_retarget_with_inherited_and_new_routes_in_same_file(self):
        _write(self.tmpdir, "README", "root")
        root = self._commit("root")
        _write(self.tmpdir, "server/channels/api4/post.go", _HANDLE)
        self._commit("upstream route")
        _git(self.tmpdir, "checkout", "-b", "feature")
        _write(self.tmpdir, "server/channels/api4/post.go", _HANDLE + _HANDLE_BAR)
        head = self._commit("feature route")
        self._point_checker(root, head)
        result = checker.check_api(checker.split_patch_by_file(checker.get_full_patch()))
        self.assertEqual(result.additions, ["`POST /api/v4/bar` (`getBar`)"])
        self.assertEqual(result.removals, [])

    def test_rename_compares_source_snapshot(self):
        path = "server/channels/api4/old.go"
        dest = "server/channels/api4/new.go"
        _write(self.tmpdir, path, _HANDLE)
        base = self._commit("base")
        _git(self.tmpdir, "checkout", "-b", "feature")
        _git(self.tmpdir, "mv", path, dest)
        head = self._commit("rename")
        self._point_checker(base, head)
        patches = checker.split_patch_by_file(checker.get_full_patch())
        self.assertIn("rename from " + path, patches[dest])
        self.assertFalse(checker.check_api(patches).has_findings())

    def test_rename_that_removes_a_route_reports_the_removal(self):
        path = "server/channels/api4/old.go"
        dest = "server/channels/api4/new.go"
        both = _HANDLE.replace("}\n", '\tr.Handle("/api/v4/baz", r.APIHandler(getBaz)).Methods("GET")\n}\n')
        _write(self.tmpdir, path, both)
        base = self._commit("base")
        _git(self.tmpdir, "checkout", "-b", "feature")
        _git(self.tmpdir, "mv", path, dest)
        _write(self.tmpdir, dest, _HANDLE)
        head = self._commit("rename and drop /baz")
        self._point_checker(base, head, "master")
        patches = checker.split_patch_by_file(checker.get_full_patch())
        self.assertIn("rename from " + path, patches[dest])
        result = checker.check_api(patches)
        self.assertEqual(result.removals, ["`GET /api/v4/baz` (`getBaz`)"])
        self.assertEqual(result.additions, [])

    def test_base_advancement_does_not_appear_as_removal(self):
        _write(self.tmpdir, "README", "root")
        self._commit("root")
        _git(self.tmpdir, "checkout", "-b", "feature")
        _write(self.tmpdir, "server/channels/api4/bar.go", _HANDLE_BAR)
        head = self._commit("feature route")
        _git(self.tmpdir, "checkout", "master")
        _write(self.tmpdir, "server/channels/api4/post.go", _HANDLE)
        base = self._commit("upstream route")
        self._point_checker(base, head)
        result = checker.check_api(checker.split_patch_by_file(checker.get_full_patch()))
        self.assertEqual(result.additions, ["`POST /api/v4/bar` (`getBar`)"])
        self.assertEqual(result.removals, [])

    def test_endpoints_master_already_has_are_not_reported_again(self):
        """A stacked PR carries the first PR's raw commits; master has them squashed."""
        _write(self.tmpdir, "server/channels/api4/api.go", _API_ROUTES)
        _write(self.tmpdir, "server/channels/api4/properties.go", "package api4\n")
        self._commit("root")

        _git(self.tmpdir, "checkout", "-b", "stack")
        _write(self.tmpdir, "server/channels/api4/properties.go", _OPTIONS_ROUTES)
        self._commit("first PR, before it was squashed")

        _git(self.tmpdir, "checkout", "master")
        _write(self.tmpdir, "server/channels/api4/properties.go", _OPTIONS_ROUTES)
        self._commit("first PR, squashed into master")
        master = _git(self.tmpdir, "rev-parse", "HEAD")

        _git(self.tmpdir, "checkout", "stack")
        _git(self.tmpdir, "merge", "master", "-m", "merge master")
        _write(self.tmpdir, "server/channels/api4/properties.go",
               _OPTIONS_ROUTES.replace("}\n", '\tapi.BaseRoutes.Properties.Handle("/new", api.APISessionRequired(newOne)).Methods(http.MethodPost)\n}\n'))
        head = self._commit("second PR")

        self._point_checker(master, head)
        result = checker.check_api(checker.split_patch_by_file(checker.get_full_patch()))
        self.assertEqual(result.additions, ["`POST /properties/new` (`newOne`)"])
        self.assertEqual(result.removals, [])

    def test_a_route_on_a_subrouter_is_reported_with_its_prefix(self):
        _write(self.tmpdir, "server/channels/api4/api.go", _API_ROUTES)
        _write(self.tmpdir, "server/channels/api4/properties.go", "package api4\n")
        base = self._commit("root")
        _git(self.tmpdir, "checkout", "-b", "feature")
        _write(self.tmpdir, "server/channels/api4/properties.go", _OPTIONS_ROUTES)
        head = self._commit("add routes")

        self._point_checker(base, head)
        result = checker.check_api(checker.split_patch_by_file(checker.get_full_patch()))
        self.assertIn(
            "`DELETE /properties/groups/{group_name}/{object_type}/fields/{field_id}/options` (`deletePropertyFieldOptions`)",
            result.additions,
        )
        self.assertFalse(any(item.startswith("`DELETE /`") for item in result.additions))

    def test_stack_that_never_took_master_in_adds_nothing_master_already_has(self):
        """The #37851 case: its raw commits are in the stack, master has them squashed."""
        _write(self.tmpdir, "server/channels/api4/post.go", "package api4\n")
        self._commit("root")

        _git(self.tmpdir, "checkout", "-b", "stack")
        _write(self.tmpdir, "server/channels/api4/post.go", _HANDLE)
        self._commit("first PR, before it was squashed")

        _git(self.tmpdir, "checkout", "master")
        _write(self.tmpdir, "server/channels/api4/post.go", _HANDLE)
        self._commit("first PR, squashed into master")
        master = _git(self.tmpdir, "rev-parse", "HEAD")

        _git(self.tmpdir, "checkout", "stack")  # never merged master
        _write(self.tmpdir, "server/channels/api4/bar.go", _HANDLE_BAR)
        head = self._commit("second PR")

        self._point_checker(master, head, "master")
        result = checker.check_api(checker.split_patch_by_file(checker.get_full_patch()))
        self.assertEqual(result.additions, ["`POST /api/v4/bar` (`getBar`)"])
        self.assertEqual(result.removals, [])

    def test_cherry_pick_to_a_release_branch_is_compared_with_that_branch(self):
        _write(self.tmpdir, "server/channels/api4/post.go", "package api4\n")
        _write(self.tmpdir, "README", "start\n")
        self._commit("root")
        _git(self.tmpdir, "checkout", "-b", "release-12.0")
        _write(self.tmpdir, "RELEASE", "12.0\n")
        self._commit("release-only commit")
        release_tip = _git(self.tmpdir, "rev-parse", "HEAD")

        _git(self.tmpdir, "checkout", "master")
        _write(self.tmpdir, "server/channels/api4/post.go", _HANDLE)
        master_api = self._commit("add GET /foo on master")

        _git(self.tmpdir, "checkout", "-b", "pick", "release-12.0")
        _git(self.tmpdir, "cherry-pick", master_api)
        head = _git(self.tmpdir, "rev-parse", "HEAD")

        self._point_checker(release_tip, head, "release-12.0")
        result = checker.check_api(checker.split_patch_by_file(checker.get_full_patch()))
        self.assertEqual(result.additions, ["`GET /api/v4/foo` (`getFoo`)"])

    def test_a_release_branch_pr_is_compared_with_the_release_line_not_master(self):
        # The release line added /foo and a new file after it was cut from master; a PR to the
        # release branch that removes /foo and edits that file is judged against the release line.
        _write(self.tmpdir, "server/channels/api4/post.go", "package api4\n")
        self._commit("root")
        _git(self.tmpdir, "checkout", "-b", "release-12.0")
        _write(self.tmpdir, "server/channels/api4/post.go", _HANDLE)
        _write(self.tmpdir, "server/channels/api4/extra.go", "package api4\n")
        release_tip = self._commit("release-only: GET /foo and extra.go")

        _git(self.tmpdir, "checkout", "-b", "fix", "release-12.0")
        _write(self.tmpdir, "server/channels/api4/post.go", "package api4\n")
        _write(self.tmpdir, "server/channels/api4/extra.go", "package api4\n\n// a comment\n")
        head = self._commit("remove GET /foo and touch extra.go on the release branch")

        _git(self.tmpdir, "checkout", "master")
        _write(self.tmpdir, "README", "master moves on\n")
        self._commit("master moves on")

        self._point_checker(release_tip, head, "release-12.0")
        result = checker.check_api(checker.split_patch_by_file(checker.get_full_patch()))
        self.assertEqual(result.removals, ["`GET /api/v4/foo` (`getFoo`)"])
        self.assertNotIn("🆕 New API file: `extra.go`", result.changes)

    def test_a_route_master_already_removed_is_not_this_prs_removal(self):
        both = _HANDLE.replace("}\n", '\tr.Handle("/api/v4/baz", r.APIHandler(getBaz)).Methods("GET")\n}\n')
        _write(self.tmpdir, "server/channels/api4/post.go", both)
        self._commit("root")

        _git(self.tmpdir, "checkout", "-b", "stack")
        _write(self.tmpdir, "server/channels/api4/post.go", "package api4\n")
        head = self._commit("the stack removes both routes")

        _git(self.tmpdir, "checkout", "master")
        _write(self.tmpdir, "server/channels/api4/post.go",
               'package api4\n\nfunc Init() {\n\tr.Handle("/api/v4/baz", r.APIHandler(getBaz)).Methods("GET")\n}\n')
        self._commit("another PR removes /foo on master")
        master = _git(self.tmpdir, "rev-parse", "HEAD")

        self._point_checker(master, head, "master")
        result = checker.check_api(checker.split_patch_by_file(checker.get_full_patch()))
        self.assertEqual(result.removals, ["`GET /api/v4/baz` (`getBaz`)"], "/foo went with the other PR")
        self.assertEqual(result.additions, [])

    def test_net_changes_without_a_known_tip_uses_the_merge_base_and_head_alone(self):
        self.assertEqual(checker.net_changes({"a", "b"}, {"b", "c"}, None), ({"c"}, {"a"}))
        self.assertEqual(checker.net_changes({"a", "b"}, {"b", "c"}, {"c"}), (set(), set()))
        self.assertEqual(checker.net_changes({"a", "b"}, {"b", "c"}, {"a"}), ({"c"}, {"a"}))


class ApiNoticeTest(unittest.TestCase):
    def _check(self, path: str, patch_text: str, base_src: str, head_src: str):
        files = {("base", path): base_src, ("head", path): head_src}
        with patch.object(checker, "_comparison_base", return_value="base"), \
                patch.object(checker, "HEAD_SHA", "head"), \
                patch.object(checker, "file_at_base_tip", return_value=None), \
                patch.object(checker, "file_at", side_effect=lambda ref, p: files.get((ref, p), "")):
            return checker.check_api({path: patch_text})

    def test_new_file_notices_for_unparsed_routes(self):
        path = "server/channels/api4/new.go"
        for source, expected_endpoints, expected_notice in [
            (_HANDLE, True, True),
            (_HANDLE.replace('"/api/v4/foo"', '`/api/v4/foo`'), False, True),
            (_HANDLE.replace('r.APIHandler(getFoo)', 'customHandler'), False, True),
            ('package api4', False, False),
        ]:
            with self.subTest(source=source):
                result = self._check(path, "new file mode 100644", "", source)
                self.assertEqual(bool(result.additions), expected_endpoints)
                self.assertEqual(bool(result.changes), expected_notice)

    def test_deleted_file_notice_still_requires_parsed_endpoint(self):
        path = "server/channels/api4/old.go"
        for source, expected in [(_HANDLE, True), (_HANDLE.replace('"/api/v4/foo"', '`/api/v4/foo`'), False)]:
            with self.subTest(source=source):
                result = self._check(path, "deleted file mode 100644", source, "")
                self.assertEqual(bool(result.changes), expected)


class NoteCleanupTest(unittest.TestCase):
    def test_cleanup_preserves_human_notes_inside_and_outside_fence(self):
        human = "Added ``Config.Human`` configuration setting."
        body = human + "\n```release-note\n" + human + "\n```"
        generated = checker.inject_note(body, "Added ``Config.Generated`` configuration setting.")
        self.assertEqual(checker.inject_note(generated, ""), body)

    def test_cleanup_restores_none(self):
        body = "#### Release Note\n```release-note\nNONE\n```"
        generated = checker.inject_note(body, "Added ``Config.Generated`` configuration setting.")
        self.assertEqual(checker.inject_note(generated, ""), body)

    def test_generated_notes_are_replaced_idempotently(self):
        for body in ["```release-note\nNONE\n```", "```release-note\nhuman\n```"]:
            with self.subTest(body=body):
                first = checker.inject_note(body, "old generated note")
                second = checker.inject_note(first, "new generated note")
                self.assertNotIn("old generated note", second)
                self.assertEqual(checker.inject_note(second, "new generated note"), second)

    def test_description_without_generated_notes_is_left_alone(self):
        # The PR template ends with an empty fence the author has yet to fill.
        with open(os.path.join(os.path.dirname(__file__), "..", "PULL_REQUEST_TEMPLATE.md"), encoding="utf-8") as fh:
            template = fh.read()
        for body in [template, template.replace("\n", "\r\n"), "```release-note\n\n```", "description"]:
            with self.subTest(body=body):
                self.assertEqual(checker.inject_note(body, ""), body.replace("\r\n", "\n"))

    def test_notes_go_in_the_fence_outside_html_comments(self):
        with open(os.path.join(os.path.dirname(__file__), "..", "PULL_REQUEST_TEMPLATE.md"), encoding="utf-8") as fh:
            template = fh.read()
        note = "Added ``Config.Generated`` configuration setting."
        generated = checker.inject_note(template, note)
        fence = checker._release_note_fence(generated)
        self.assertEqual(fence.group(2), "\n" + note + "\n")
        self.assertGreater(fence.start(), template.rindex("-->"))
        self.assertIn("Example:\n```release-note\nAdded new API endpoints", generated)
        # Cleanup gives NONE back, not the blank fence the template had.
        self.assertTrue(checker.inject_note(generated, "").rstrip().endswith("```release-note\nNONE\n```"))

    def test_generated_lines_stay_out_of_the_fence_markup(self):
        generated = checker.inject_note("```release-note\nNONE\n```", "Added ``Config.X`` configuration setting.")
        fence = checker._release_note_fence(generated)
        self.assertEqual(fence.group(2), "\nAdded ``Config.X`` configuration setting.\n")

    def test_crlf_description_is_cleaned_without_duplicates(self):
        first = checker.inject_note("```release-note\r\nNONE\r\n```", "note")
        second = checker.inject_note(first.replace("\n", "\r\n"), "note")
        self.assertEqual(second, first)
        self.assertEqual(second.count("\nnote\n"), 1)

    def test_blocks_from_earlier_versions_are_not_duplicated(self):
        marked = ("```release-note\n<!-- config-change-checker:start -->\nAdded ``Config.Foo`` configuration setting."
                  "\n<!-- config-change-checker:end -->\n```")
        unmarked = "```release-note\nAdded ``Config.Foo`` configuration setting.\n```"
        for body in [marked, unmarked]:
            with self.subTest(body=body):
                result = checker.inject_note(body, "Added ``Config.Foo`` configuration setting.")
                self.assertEqual(result.count("Added ``Config.Foo``"), 1)
                self.assertNotIn("config-change-checker:start", result)
        self.assertEqual(checker.inject_note(marked, ""), "```release-note\nNONE\n```")

    def test_description_without_fence_is_not_edited(self):
        for body in ["## Release Notes\nfoo", "description", ""]:
            with self.subTest(body=body):
                self.assertEqual(checker.inject_note(body, "note"), body)

    def test_repeated_runs_do_not_grow_the_description(self):
        for body in ["```release-note\nNONE\n```", "## Release Notes\n```release-note\nfoo\n```"]:
            with self.subTest(body=body):
                generated = checker.inject_note(body, "note")
                for _ in range(3):
                    generated = checker.inject_note(checker.inject_note(generated, ""), "note")
                self.assertEqual(checker.inject_note(body, "note"), generated)
                self.assertEqual(checker.inject_note(generated, ""), body)

    def test_import_without_workflow_inputs_or_git_repository(self):
        script = os.path.abspath(checker.__file__)
        env = {k: v for k, v in os.environ.items() if k not in (
            "GITHUB_TOKEN", "PR_NUMBER", "BASE_SHA", "HEAD_SHA",
        )}
        with tempfile.TemporaryDirectory() as cwd:
            subprocess.run([
                __import__("sys").executable, "-c",
                "import sys; sys.path.insert(0, sys.argv[1]); import check_config_changes_ci",
                os.path.dirname(script),
            ], cwd=cwd, env=env, check=True, capture_output=True)


class NothingToCleanUpTest(unittest.TestCase):
    """When a run without findings may skip the GitHub API entirely."""

    def setUp(self):
        self.tmpdir = tempfile.mkdtemp()
        self.old_cwd = os.getcwd()
        os.chdir(self.tmpdir)
        _git(self.tmpdir, "init", "-b", "master")
        _git(self.tmpdir, "config", "user.email", "test@example.com")
        _git(self.tmpdir, "config", "user.name", "Test")
        _write(self.tmpdir, "server/channels/api4/foo.go", _HANDLE)
        self.base = self._commit("base")
        _git(self.tmpdir, "checkout", "-b", "feature")

    def tearDown(self):
        os.chdir(self.old_cwd)
        shutil.rmtree(self.tmpdir)
        checker.reset_git_caches()

    def _commit(self, message: str) -> str:
        _git(self.tmpdir, "add", "-A")
        _git(self.tmpdir, "commit", "-m", message)
        return _git(self.tmpdir, "rev-parse", "HEAD")

    def _check(self, body: str, **event) -> bool:
        checker.BASE_SHA = self.base
        checker.HEAD_SHA = _git(self.tmpdir, "rev-parse", "HEAD")
        checker.reset_git_caches()
        return checker.nothing_to_clean_up({"pull_request": {"body": body}, **event})

    def test_unwatched_change_with_a_clean_description_skips_the_api(self):
        _write(self.tmpdir, "README.md", "docs\n")
        self._commit("docs only")
        for body in ["```release-note\nNONE\n```", "```release-note\r\nhuman\r\n```", "", None]:
            with self.subTest(body=body):
                self.assertTrue(self._check(body))

    def test_a_description_with_earlier_entries_needs_the_api(self):
        _write(self.tmpdir, "README.md", "docs\n")
        self._commit("docs only")
        body = checker.inject_note("```release-note\nNONE\n```", "Added ``X`` configuration setting.")
        self.assertFalse(self._check(body))

    def test_a_watched_path_touched_and_reverted_needs_the_api(self):
        """An earlier run may have written lines the event's description doesn't show yet."""
        _write(self.tmpdir, "server/channels/api4/foo.go", _HANDLE_BAR)
        self._commit("add bar")
        _write(self.tmpdir, "server/channels/api4/foo.go", _HANDLE)
        self._commit("revert bar")
        self.assertFalse(self._check("```release-note\nNONE\n```"))

    def test_a_base_change_needs_the_api(self):
        _write(self.tmpdir, "README.md", "docs\n")
        self._commit("docs only")
        self.assertFalse(self._check("```release-note\nNONE\n```", changes={"base": {"ref": {"from": "release-12.0"}}}))

    def test_an_unknown_event_needs_the_api(self):
        self.assertFalse(checker.nothing_to_clean_up({}))

    def test_load_event_reads_the_actions_event_file(self):
        with tempfile.NamedTemporaryFile("w", suffix=".json", delete=False) as fh:
            fh.write('{"pull_request": {"body": "b"}}')
        self.addCleanup(os.remove, fh.name)
        with patch.dict(os.environ, {"GITHUB_EVENT_PATH": fh.name}):
            self.assertEqual(checker.load_event(), {"pull_request": {"body": "b"}})
        with patch.dict(os.environ, {"GITHUB_EVENT_PATH": fh.name + ".missing"}):
            self.assertEqual(checker.load_event(), {})


_API_ROUTES = (
    'package api4\n\n'
    'func Init(api *API) {\n'
    '\tapi.BaseRoutes.Properties = api.BaseRoutes.APIRoot.PathPrefix("/properties").Subrouter()\n'
    '\tapi.BaseRoutes.PropertyFields = api.BaseRoutes.Properties.PathPrefix("/groups/{group_name:[a-z][a-z0-9_]*}/{object_type:[a-z]+}/fields").Subrouter()\n'
    '\tapi.BaseRoutes.PropertyField = api.BaseRoutes.PropertyFields.PathPrefix("/{field_id:[A-Za-z0-9]+}").Subrouter()\n'
    '\tapi.BaseRoutes.PropertyFieldOptions = api.BaseRoutes.PropertyField.PathPrefix("/options").Subrouter()\n'
    '}\n'
)

_OPTIONS_ROUTES = (
    'package api4\n\n'
    'func (api *API) InitProperties() {\n'
    '\tapi.BaseRoutes.PropertyFieldOptions.Handle("", api.APISessionRequired(getPropertyFieldOptions)).Methods(http.MethodGet)\n'
    '\tapi.BaseRoutes.PropertyFieldOptions.Handle("", api.APISessionRequired(deletePropertyFieldOptions)).Methods(http.MethodDelete)\n'
    '\tapi.BaseRoutes.Properties.Handle("/ping", api.APISessionRequired(pingProperties)).Methods(http.MethodGet)\n'
    '}\n'
)


class HandlerOptionsTest(unittest.TestCase):
    def test_a_route_with_handler_options_is_the_same_endpoint(self):
        plain = 'api.BaseRoutes.Channel.Handle("", api.APISessionRequired(getChannel)).Methods(http.MethodGet)'
        flagged = 'api.BaseRoutes.Channel.Handle("", api.APISessionRequired(getChannel, handlerParamScopedSession)).Methods(http.MethodGet)'
        two_options = 'api.BaseRoutes.Channel.Handle("", api.APISessionRequired(getChannel, handlerParamFileAPI, handlerParamScopedSession)).Methods(http.MethodGet)'
        expected = {("/", "getChannel", "GET")}
        self.assertEqual(checker._parse_endpoints(plain), expected)
        self.assertEqual(checker._parse_endpoints(flagged), expected)
        self.assertEqual(checker._parse_endpoints(two_options), expected)


class RoutePrefixTest(unittest.TestCase):
    def test_subrouter_prefixes_chain_from_their_parents(self):
        prefixes = checker._route_prefixes(_API_ROUTES)
        self.assertEqual(prefixes["Properties"], "/properties")
        self.assertEqual(
            prefixes["PropertyFieldOptions"],
            "/properties/groups/{group_name:[a-z][a-z0-9_]*}/{object_type:[a-z]+}/fields/{field_id:[A-Za-z0-9]+}/options",
        )

    def test_a_route_on_a_subrouter_keeps_its_prefix(self):
        endpoints = checker._parse_endpoints(_OPTIONS_ROUTES, checker._route_prefixes(_API_ROUTES))
        options = "/properties/groups/{group_name}/{object_type}/fields/{field_id}/options"
        self.assertEqual(endpoints, {
            (options, "getPropertyFieldOptions", "GET"),
            (options, "deletePropertyFieldOptions", "DELETE"),
            ("/properties/ping", "pingProperties", "GET"),
        })

    def test_a_path_variable_whose_pattern_has_braces_is_shortened_whole(self):
        # api4/health_dashboard.go: the pattern's own {32} must not leave a stray brace.
        src = ('\tapi.BaseRoutes.HealthFindings.Handle("/{fingerprint:[a-f0-9]{32}}/mute", '
               'api.APISessionRequired(muteHealthFinding)).Methods(http.MethodPost)\n')
        self.assertEqual(checker._parse_endpoints(src, {"HealthFindings": "/health/findings"}),
                         {("/health/findings/{fingerprint}/mute", "muteHealthFinding", "POST")})
        self.assertEqual(checker._shorten_path_vars("/{a:[0-9]{2,3}}/{b}/{c:x}"), "/{a}/{b}/{c}")

    def test_routes_chain_back_to_the_api_root(self):
        # #39527 and #39528 wrote "GET /posts" and "GET /signup_available": the root and the
        # subrouter prefix were lost.
        api = ('\tapi.BaseRoutes.APIRoot = srv.Router.PathPrefix(model.APIURLSuffix).Subrouter()\n'
               '\tapi.BaseRoutes.APIRoot5 = srv.Router.PathPrefix(model.APIURLSuffixV5).Subrouter()\n'
               '\tapi.BaseRoutes.Usage = api.BaseRoutes.APIRoot.PathPrefix("/usage").Subrouter()\n'
               '\tapi.BaseRoutes.HostedCustomer = api.BaseRoutes.APIRoot.PathPrefix("/hosted_customer").Subrouter()\n')
        usage = ('\tapi.BaseRoutes.Usage.Handle("/posts", api.APISessionRequired(getPostsUsage)).Methods(http.MethodGet)\n'
                 '\tapi.BaseRoutes.HostedCustomer.Handle("/signup_available", '
                 'api.APISessionRequired(handleSignupAvailable)).Methods(http.MethodGet)\n'
                 '\tsomeOtherRouter.Handle("/loose", api.APISessionRequired(loose)).Methods(http.MethodGet)\n')
        self.assertEqual(checker._route_prefixes(api)["APIRoot5"], "/api/v5")
        self.assertEqual(checker._parse_endpoints(usage, checker._route_prefixes(api)) - {("/loose", "loose", "GET")}, {
            ("/api/v4/usage/posts", "getPostsUsage", "GET"),
            ("/api/v4/hosted_customer/signup_available", "handleSignupAvailable", "GET"),
        })
        # The changelog reads the router as a whole and leaves out a route on an unknown receiver.
        self.assertEqual(checker.router_endpoints([usage], api), {
            ("/api/v4/usage/posts", "getPostsUsage", "GET"),
            ("/api/v4/hosted_customer/signup_available", "handleSignupAvailable", "GET"),
        })

    def test_a_route_on_an_unknown_router_keeps_its_own_path(self):
        self.assertEqual(checker._parse_endpoints(_HANDLE), {("/api/v4/foo", "getFoo", "GET")})


if __name__ == "__main__":
    unittest.main()
