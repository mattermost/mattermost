import {test} from 'node:test';
import assert from 'node:assert/strict';
import {spawnSync} from 'node:child_process';
import {mkdtempSync, readFileSync, rmSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {MARKER, buildUserPrompt, normalizeAnswer, renderComment, systemPrompt} from './descriptions.mjs';
import {DATA_NOTICE} from '../lib/untrusted.mjs';

const here = new URL('.', import.meta.url).pathname;
const run = (script, args, env = {}) =>
  spawnSync(process.execPath, [join(here, script), ...args], {encoding: 'utf8', env: {PATH: process.env.PATH, ...env}});

const REVIEW = {
  base: 'abc',
  webapp: {
    keys: {
      'admin.elasticsearch.caTitle': {english: 'CA path:', description: 'Field label on the Elasticsearch admin page'},
      'admin.search.title': {english: 'Search', description: '', change: 'added'},
    },
    removed: {'admin.sidebar.elasticsearch': {english: 'Elasticsearch', description: 'Sidebar entry'}},
    omitted: 0,
  },
  server: {keys: {}, removed: {}, omitted: 0},
};

const empty = {webapp: {}, server: {}};
const change = {english: 'CA path:', before: 'On the Elasticsearch page', after: 'On the Search page', reason: 'The page was renamed.'};

test('the system prompt asks for exactly what normalizeAnswer and fix_stale_descriptions.mjs read', () => {
  // A contract that stops naming a field does not fail: every answer quietly loses it.
  const prompt = systemPrompt();
  for (const field of ['"webapp"', '"server"', '"description"', '"reason"', '"summary"']) {
    assert.ok(prompt.includes(field), `the prompt no longer asks for ${field}`);
  }
  assert.match(prompt, /Only the diff counts as evidence/);
  assert.match(prompt, /Never empty the\s+description of a key whose `change` is `added`/);
});

test('the user prompt carries the keys, the removed keys and the diff as untrusted data', () => {
  const prompt = buildUserPrompt({review: REVIEW, diff: '+<b>new</b>', prTitle: 'Rename', prBody: ''});
  assert.ok(prompt.startsWith(DATA_NOTICE));
  assert.match(prompt, /<keys-under-review>[\s\S]*admin\.elasticsearch\.caTitle[\s\S]*"change": "added"[\s\S]*admin\.sidebar\.elasticsearch[\s\S]*<\/keys-under-review>/);
  assert.match(prompt, /<code-diff>\n\+&lt;b&gt;new&lt;\/b&gt;\n<\/code-diff>/);
  assert.doesNotMatch(prompt, /pull-request-description/);
});

test('normalizeAnswer keeps only string descriptions of keys under review', () => {
  const answer = normalizeAnswer({
    webapp: {
      'admin.elasticsearch.caTitle': {description: '  On the Search page  ', reason: 'Renamed.'},
      'admin.search.title': {description: 42, reason: 'Not a string'},
      'admin.ldap.title': {description: 'Not under review', reason: 'x'},
      constructor: {description: 'x', reason: 'x'},
    },
    server: 'nonsense',
    summary: 'The page was renamed.',
  }, REVIEW);
  assert.deepEqual(answer, {webapp: {'admin.elasticsearch.caTitle': {description: 'On the Search page', reason: 'Renamed.'}}, server: {}});
  assert.deepEqual(normalizeAnswer(null, REVIEW), empty);
});

test('renderComment says nothing when nothing changed and there is no comment to update', () => {
  const report = {written: empty, inSource: empty, refused: []};
  assert.equal(renderComment({report, mode: 'suggested', sha: 'abcdef1234567', hadComment: false}), null);
  const update = renderComment({report, mode: 'suggested', sha: 'abcdef1234567', hadComment: true});
  assert.ok(update.startsWith(MARKER));
  assert.match(update, /still accurate/);
});

test('renderComment suggests a patch, or names the commit that applied it', () => {
  const report = {written: {webapp: {'admin.elasticsearch.caTitle': change}, server: {}}, inSource: empty, refused: []};
  const patch = '-    "description": "On the Elasticsearch page"\n+    "description": "On the Search page"\n';

  const suggested = renderComment({report, mode: 'suggested', sha: 'abcdef1234567', patch});
  assert.match(suggested, /`webapp` `admin\.elasticsearch\.caTitle`: The page was renamed\./);
  assert.match(suggested, /> On the Elasticsearch page[\s\S]*> On the Search page/);
  assert.match(suggested, /```diff\n-    "description"/);

  const committed = renderComment({report, mode: 'committed', sha: 'abcdef1234567', commit: '0123456789abcdef', patch});
  assert.match(committed, /in 0123456789\./);
  assert.doesNotMatch(committed, /```diff/);
});

test('renderComment lists descriptions held in source apart, with their file', () => {
  const report = {written: empty, inSource: {webapp: {'admin.search.title': {...change, source: 'webapp/channels/src/x.tsx'}}, server: {}}, refused: []};
  const body = renderComment({report, mode: 'suggested', sha: 'abc'});
  assert.match(body, /message descriptor in source[\s\S]*`admin\.search\.title` \(described in `webapp\/channels\/src\/x\.tsx`\)/);
});

test('review.mjs answers with no corrections, and asks no model, when no key is under review', () => {
  const workdir = mkdtempSync(join(tmpdir(), 'i18n-descriptions-'));
  try {
    writeFileSync(join(workdir, 'review.json'), JSON.stringify({base: 'abc', webapp: {keys: {}, removed: {}, omitted: 0}, server: {keys: {}, removed: {}, omitted: 0}}));
    const r = run('review.mjs', ['--workdir', workdir]);
    assert.equal(r.status, 0, r.stderr);
    assert.deepEqual(JSON.parse(readFileSync(join(workdir, 'redescribed.json'), 'utf8')), empty);
  } finally {
    rmSync(workdir, {recursive: true, force: true});
  }
});

test('report.mjs --dry-run prints the comment for what fix_stale_descriptions.mjs wrote', () => {
  const workdir = mkdtempSync(join(tmpdir(), 'i18n-descriptions-'));
  try {
    writeFileSync(join(workdir, 'redescribed-report.json'), JSON.stringify({written: {webapp: {'admin.elasticsearch.caTitle': change}, server: {}}, inSource: empty, refused: []}));
    const r = run('report.mjs', ['--workdir', workdir, '--mode', 'suggested', '--dry-run'], {PR_HEAD_SHA: 'abcdef1234567'});
    assert.equal(r.status, 0, r.stderr);
    assert.ok(r.stdout.startsWith(MARKER));
    assert.match(r.stdout, /`admin\.elasticsearch\.caTitle`: The page was renamed\./);
    assert.match(r.stdout, /Checked at abcdef1234\b/);
  } finally {
    rmSync(workdir, {recursive: true, force: true});
  }
});

test('renderComment cannot forge the sticky marker, inject HTML, or mention anyone', () => {
  const hostile = {...change, after: `${MARKER} <img src=x> @someone`, reason: '<!-- i18n-descriptions:v1 --> ping @team'};
  const report = {written: {webapp: {'admin.elasticsearch.caTitle': hostile}, server: {}}, inSource: empty, refused: []};
  const body = renderComment({report, mode: 'committed', sha: 'abc', commit: 'def', summary: '@all done'});
  assert.equal(body.split(MARKER).length, 2, 'only the real marker');
  assert.doesNotMatch(body, /<img/);
  assert.doesNotMatch(body, /@(someone|team|all)/);
});
