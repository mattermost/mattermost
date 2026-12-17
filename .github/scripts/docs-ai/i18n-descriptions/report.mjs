#!/usr/bin/env node
/*
 * Upsert the sticky comment saying which descriptions were corrected, or print
 * it with --dry-run.
 *
 *   node report.mjs --workdir <dir> --mode committed|suggested [--commit <sha>] [--patch-file <f>] [--dry-run]
 *
 * Reads GITHUB_REPOSITORY, PR_NUMBER, PR_HEAD_SHA and GITHUB_TOKEN.
 */
import {appendFileSync, existsSync, readFileSync} from 'node:fs';
import {join} from 'node:path';
import {findStickyComment, upsertStickyComment} from '../lib/github.mjs';
import {MARKER, renderComment} from './descriptions.mjs';

function arg(name) {
  const i = process.argv.indexOf(`--${name}`);
  return i === -1 ? null : process.argv[i + 1];
}
const dryRun = process.argv.includes('--dry-run');
const readIf = (path) => (path && existsSync(path) ? readFileSync(path, 'utf8') : '');

const workdir = arg('workdir');
const mode = arg('mode');
if (!workdir || !['committed', 'suggested'].includes(mode)) {
  console.error('usage: report.mjs --workdir <dir> --mode committed|suggested [--commit <sha>] [--patch-file <f>] [--dry-run]');
  process.exit(2);
}

const {GITHUB_REPOSITORY: repo, PR_NUMBER: pr, PR_HEAD_SHA: sha, GITHUB_STEP_SUMMARY: stepSummary} = process.env;
const reportFile = join(workdir, 'redescribed-report.json');
const report = existsSync(reportFile) ? JSON.parse(readFileSync(reportFile, 'utf8')) : {written: {}, inSource: {}, refused: []};
const existing = dryRun ? null : await findStickyComment(repo, pr, {marker: MARKER});

const body = renderComment({
  report,
  mode,
  sha,
  commit: arg('commit'),
  patch: readIf(arg('patch-file')),
  summary: readIf(join(workdir, 'summary.txt')),
  hadComment: Boolean(existing),
});

if (stepSummary) {
  appendFileSync(stepSummary, `${body ?? 'No descriptions needed correcting.'}\n`);
  if (report.refused?.length) {
    appendFileSync(stepSummary, `\nRefused:\n\n${report.refused.map((r) => `- ${r}`).join('\n')}\n`);
  }
}
if (!body) {
  console.log('nothing to report');
} else if (dryRun) {
  console.log(body);
} else {
  const {action, id} = await upsertStickyComment(repo, pr, {marker: MARKER, body});
  console.log(`${action} comment ${id}`);
}
