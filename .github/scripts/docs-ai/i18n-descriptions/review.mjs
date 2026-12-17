#!/usr/bin/env node
/*
 * Ask the model which descriptions under review the pull request made untrue,
 * and write its corrections to <workdir>/redescribed.json for
 * i18n/scripts/fix_stale_descriptions.mjs.
 *
 *   node review.mjs --workdir <dir> [--pr-title-file <f>] [--pr-body-file <f>]
 */
import {existsSync, readFileSync, writeFileSync} from 'node:fs';
import {join} from 'node:path';
import {complete, parseJson, usageLine} from '../lib/anthropic.mjs';
import {buildUserPrompt, keyCount, normalizeAnswer, systemPrompt} from './descriptions.mjs';

const MODEL = process.env.I18N_DESCRIPTIONS_MODEL || 'claude-sonnet-4-6';

function arg(name) {
  const i = process.argv.indexOf(`--${name}`);
  return i === -1 ? null : process.argv[i + 1];
}

const readIfSet = (name) => {
  const path = arg(name);
  return path && existsSync(path) ? readFileSync(path, 'utf8') : '';
};

const workdir = arg('workdir');
if (!workdir) {
  console.error('usage: review.mjs --workdir <dir> [--pr-title-file <f>] [--pr-body-file <f>]');
  process.exit(2);
}

const review = JSON.parse(readFileSync(join(workdir, 'review.json'), 'utf8'));
const out = join(workdir, 'redescribed.json');
if (!keyCount(review)) {
  writeFileSync(out, JSON.stringify({webapp: {}, server: {}}, null, 2) + '\n');
  console.log('no keys under review');
  process.exit(0);
}

const {text, usage, stopReason} = await complete({
  model: MODEL,
  system: systemPrompt(),
  userPrompt: buildUserPrompt({
    review,
    diff: readFileSync(join(workdir, 'code.diff'), 'utf8'),
    prTitle: readIfSet('pr-title-file'),
    prBody: readIfSet('pr-body-file'),
  }),
  maxTokens: 16000,
  temperature: 0,
});
console.error(`[i18n-descriptions] ${MODEL} ${usageLine(usage)}`);
if (stopReason === 'max_tokens') {
  throw new Error('the answer was cut off at max_tokens; nothing written');
}

const parsed = parseJson(text);
const answer = normalizeAnswer(parsed, review);
writeFileSync(out, JSON.stringify(answer, null, 2) + '\n');
if (typeof parsed?.summary === 'string') {
  writeFileSync(join(workdir, 'summary.txt'), parsed.summary.trim().slice(0, 500));
}
console.log(`${Object.values(answer).reduce((n, s) => n + Object.keys(s).length, 0)} description(s) to correct: ${out}`);
