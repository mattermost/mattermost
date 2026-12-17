/*
 * The translator descriptions a pull request made untrue: the model's input,
 * its answer, and the sticky comment that reports what was corrected.
 *
 * review.json and redescribed-report.json are written by the i18n pipeline
 * scripts, i18n/scripts/find_stale_descriptions.mjs and
 * fix_stale_descriptions.mjs, whose headers define their shapes.
 */

import {readFileSync} from 'node:fs';
import {join} from 'node:path';
import {PROMPTS_DIR} from '../lib/personas.mjs';
import {DATA_NOTICE, block, escape} from '../lib/untrusted.mjs';

export const MARKER = '<!-- i18n-descriptions:v1 -->';
export const SURFACES = ['webapp', 'server'];
export const SYSTEM_PROMPT = join(PROMPTS_DIR, 'i18n-descriptions.md');

const MAX_DIFF = 200_000;
const MAX_DESCRIPTION = 1000;
// GitHub refuses a comment over 65,536 characters.
const MAX_PATCH = 40_000;

export const systemPrompt = () => readFileSync(SYSTEM_PROMPT, 'utf8').trim();

export const keyCount = (review) => SURFACES.reduce((n, s) => n + Object.keys(review[s]?.keys ?? {}).length, 0);

/** The keys under review, one JSON object per surface, keys sorted. */
function keysBlock(review) {
  const out = {};
  for (const surface of SURFACES) {
    const {keys = {}, removed = {}, omitted = 0} = review[surface] ?? {};
    if (!Object.keys(keys).length && !Object.keys(removed).length) continue;
    out[surface] = {
      keys: Object.fromEntries(
        Object.entries(keys).map(([k, {english, description, change, before}]) => [
          k,
          {english, description, ...(change && {change}), ...(before && {before})},
        ]),
      ),
      ...(Object.keys(removed).length && {removed}),
      ...(omitted && {omitted}),
    };
  }
  return JSON.stringify(out, null, 1);
}

export function buildUserPrompt({review, diff, prTitle, prBody}) {
  const parts = [DATA_NOTICE, ''];
  if (prTitle) parts.push(block('pull-request-title', prTitle, {maxChars: 500}), '');
  if (prBody) parts.push(block('pull-request-description', prBody, {maxChars: 6000}), '');
  parts.push(
    block('keys-under-review', keysBlock(review), {maxChars: Infinity}),
    '',
    block('code-diff', diff, {maxChars: MAX_DIFF}),
    '',
    'Check each key under review against the diff. Return only the JSON object.',
  );
  return parts.join('\n');
}

/**
 * The model's answer, reduced to what fix_stale_descriptions.mjs reads: keys
 * under review only, each with a string description and a reason. That script
 * applies the rest of the rules; this only drops what is not an answer.
 */
export function normalizeAnswer(parsed, review) {
  const out = Object.fromEntries(SURFACES.map((s) => [s, {}]));
  for (const surface of SURFACES) {
    const listed = review[surface]?.keys ?? {};
    const answers = parsed?.[surface];
    if (!answers || typeof answers !== 'object') continue;
    for (const [k, a] of Object.entries(answers)) {
      if (!Object.hasOwn(listed, k) || typeof a?.description !== 'string') continue;
      out[surface][k] = {
        description: a.description.trim().slice(0, MAX_DESCRIPTION),
        reason: typeof a.reason === 'string' ? a.reason.trim().slice(0, 500) : '',
      };
    }
  }
  return out;
}

// Comment text from the model or a description: no HTML, no comment markers
// that could forge the sticky's, no mentions that would notify anyone.
const safe = (text) => escape(String(text ?? '')).replaceAll('@', '@\u200b').replace(/\s+/g, ' ').trim();
const quoted = (text) => (text ? `> ${safe(text)}` : '> _(empty)_');

function entry(surface, k, {before, after, reason, source}) {
  return [
    `- \`${surface}\` \`${k}\`${source ? ` (described in \`${source}\`)` : ''}: ${safe(reason)}`,
    '',
    '  Before:',
    `  ${quoted(before)}`,
    '',
    '  After:',
    `  ${quoted(after)}`,
    '',
  ].join('\n');
}

const entries = (bySurface) =>
  SURFACES.flatMap((s) => Object.entries(bySurface?.[s] ?? {}).map(([k, change]) => entry(s, k, change)));

/**
 * The sticky comment, or null when there is nothing to say and no comment to
 * update. mode is "committed", with the commit's sha, or "suggested", with the
 * patch the author can apply.
 */
export function renderComment({report, mode, sha, commit, patch, summary, hadComment}) {
  const written = entries(report.written);
  const inSource = entries(report.inSource);
  const short = (s) => (s ? s.slice(0, 10) : 'this commit');
  if (!written.length && !inSource.length) {
    if (!hadComment) return null;
    return [MARKER, '## Translator descriptions', '', `The descriptions under review at ${short(sha)} are still accurate.`].join('\n');
  }

  const body = [MARKER, '## Translator descriptions', ''];
  if (summary) body.push(safe(summary), '');
  if (written.length) {
    body.push(
      mode === 'committed'
        ? `Corrected ${written.length} en.json description(s) this pull request made untrue, in ${short(commit)}. Revert that commit, or edit the descriptions, if a correction is wrong.`
        : `${written.length} en.json description(s) no longer match what this pull request changed. Apply the patch below, or correct them yourself; translators in every language read them.`,
      '',
      ...written,
      '',
    );
    if (mode !== 'committed' && patch && patch.length <= MAX_PATCH) {
      body.push('<details><summary>Patch</summary>', '', '```diff', patch.replaceAll('```', '`\u200b``').trimEnd(), '```', '', '</details>', '');
    }
  }
  if (inSource.length) {
    body.push(
      `${inSource.length} description(s) are written in a message descriptor in source, which wins over en.json at the next extract, so they need correcting there:`,
      '',
      ...inSource,
      '',
    );
  }
  body.push(`<sub>Checked at ${short(sha)} by \`.github/workflows/i18n-descriptions.yml\`.</sub>`);
  return body.join('\n');
}
