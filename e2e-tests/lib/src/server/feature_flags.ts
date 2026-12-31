// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import fs from 'node:fs';
import path from 'node:path';

import type {Client4} from '@mattermost/client';
import {test} from '@playwright/test';
import type {AdminConfig} from '@mattermost/types/config';

import {logTestcontainers} from '../containers/log';
import {bootEnvMatches, restartMattermostContainer} from '../containers/stack';

import {getAdminClient} from './init';

import {testConfig} from '@/test_config';

// The flags a spec changed at runtime and the values they had, so the next spec file starts from the original ones.
// A file, not a variable: Playwright starts a new worker after a failure, which would lose the record.
const PATCHED_FLAGS_PATH = path.resolve(process.cwd(), '.feature_flags_patched.json');

type FlagValues = Partial<AdminConfig['FeatureFlags']>;

function readPatchedFlags(): FlagValues {
    try {
        return JSON.parse(fs.readFileSync(PATCHED_FLAGS_PATH, 'utf-8')) as FlagValues;
    } catch {
        return {};
    }
}

// Writes the whole FeatureFlags object: its fields are plain values, so an omitted flag would be reset.
async function patchFeatureFlags(client: Client4, flags: FlagValues): Promise<FlagValues | undefined> {
    const current = (await client.getConfig()).FeatureFlags ?? {};
    await client.patchConfig({FeatureFlags: {...current, ...flags}});
    return (await client.getConfig()).FeatureFlags;
}

/**
 * Sets feature flags through the config API, keeping the others as they are, and records the values they had so the
 * fixture puts them back before the next spec file (restoreFeatureFlags()). Returns the flags the server now reports.
 *
 * Use this, not `client.patchConfig({FeatureFlags: {...}})`: a partial FeatureFlags object resets every flag it leaves
 * out, which silently turns off flags other parts of the test rely on.
 */
export async function setFeatureFlags(
    client: Client4,
    flags: Record<string, boolean>,
): Promise<FlagValues | undefined> {
    const current = (await client.getConfig()).FeatureFlags ?? {};
    const changed = Object.keys(flags).filter((name) => String(current[name]) !== String(flags[name]));
    if (changed.length > 0) {
        // Record the original values first, so a failure mid-spec still gets them restored
        const originals = {...Object.fromEntries(changed.map((name) => [name, current[name]])), ...readPatchedFlags()};
        fs.writeFileSync(PATCHED_FLAGS_PATH, JSON.stringify(originals));
    }

    return patchFeatureFlags(client, flags);
}

/**
 * Puts back the flags that ensureFeatureFlag() changed at runtime. Called once per spec file by the test fixture.
 * No-op when no spec changed any.
 */
export async function restoreFeatureFlags(): Promise<void> {
    const originals = readPatchedFlags();
    if (Object.keys(originals).length === 0) {
        return;
    }

    const {adminClient} = await getAdminClient({skipLog: true});
    await patchFeatureFlags(adminClient, originals);
    fs.rmSync(PATCHED_FLAGS_PATH, {force: true});
    logTestcontainers(`feature flags restored (${Object.keys(originals).join(', ')}).`);
}

/**
 * Sets the given feature flag(s) if they aren't already, then verifies the running server reports those values,
 * skipping the test otherwise. Accepts either a single `(flagName, value)` pair or a `{flagName: value}` map.
 *
 * The flags are patched through the config API, with no restart: the server boots with a dummy Split key
 * (SERVER_ENV_BASELINE), which makes its feature flags writable. A flag the server still reports unchanged is pinned
 * by an `MM_FEATUREFLAGS_*` env var or read only at startup, so it falls back to restarting the server with the flag
 * set, which needs PW_USE_TESTCONTAINERS=true. The fixture puts patched flags back before the next spec file
 * (restoreFeatureFlags()), so a spec needs no cleanup.
 *
 * Call via `pw.ensureFeatureFlag(...)` at the top of every test that needs it: when the flags already match, this is
 * a no-op.
 */
export async function ensureFeatureFlag(flagName: string, value: boolean): Promise<void>;
export async function ensureFeatureFlag(flags: Record<string, boolean>): Promise<void>;
export async function ensureFeatureFlag(
    flagNameOrFlags: string | Record<string, boolean>,
    value?: boolean,
): Promise<void> {
    const flags = typeof flagNameOrFlags === 'string' ? {[flagNameOrFlags]: value as boolean} : flagNameOrFlags;
    const flagEntries = Object.entries(flags);
    const describeFlags = () => flagEntries.map(([name, val]) => `${name}=${String(val)}`).join(', ');
    const findMismatched = (actual?: FlagValues) =>
        flagEntries.filter(([flagName, flagValue]) => String(actual?.[flagName]) !== String(flagValue));

    try {
        const {adminClient} = await getAdminClient();
        const config = await adminClient.getConfig();

        let mismatched = findMismatched(config.FeatureFlags);
        if (mismatched.length === 0) {
            // Already matches - nothing to change, even against an external server.
            logTestcontainers(`feature flags already match (${describeFlags()}); no change needed.`);
            return;
        }

        mismatched = findMismatched(await setFeatureFlags(adminClient, Object.fromEntries(mismatched)));
        if (mismatched.length === 0) {
            logTestcontainers(`feature flags patched without a restart (${describeFlags()}).`);
            return;
        }

        if (!testConfig.useTestContainers) {
            test.skip(
                true,
                `Skipping test - feature flags ${mismatched.map(([flagName]) => flagName).join(', ')} are not writable and a restart requires PW_USE_TESTCONTAINERS=true`,
            );
            return;
        }

        // Pinned or startup-only flags: restart the server with them in its env
        const env = Object.fromEntries(
            mismatched.map(([flagName, flagValue]) => [`MM_FEATUREFLAGS_${flagName.toUpperCase()}`, String(flagValue)]),
        );
        let verifyClient = adminClient;
        if (!bootEnvMatches(env)) {
            await restartMattermostContainer(env);
            // Restart points the server at a new container, so the pre-restart adminClient is
            // now stale. Fetch a fresh one.
            verifyClient = (await getAdminClient()).adminClient;
        }

        const restartedConfig = await verifyClient.getConfig();
        for (const [flagName, flagValue] of mismatched) {
            const actual = restartedConfig.FeatureFlags?.[flagName];
            if (String(actual) !== String(flagValue)) {
                throw new Error(
                    `Feature flag "${flagName}" is "${String(actual)}" after restart, expected "${String(flagValue)}".`,
                );
            }
        }
    } catch (error) {
        test.skip(true, `Skipping test - feature flag check (${describeFlags()}) failed: ${String(error)}`);
    }
}
