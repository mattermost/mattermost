// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';

import {expect, licenseTier, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

export const PROFESSIONAL_TIER = 10;
export const ENTERPRISE_TIER = 20;

type ConfigPatch = Parameters<Client4['patchConfig']>[0];

// Rules that config alone switches on and off without breaking the server.
export const SESSION_EXTEND_OFF = {
    code: 'SESSION_EXTEND_OFF',
    title: 'ExtendSessionLengthWithActivity is disabled',
    fire: {ServiceSettings: {ExtendSessionLengthWithActivity: false}},
    clear: {ServiceSettings: {ExtendSessionLengthWithActivity: true}},
};

export const LOG_WEBHOOK_PAYLOADS = {
    code: 'LOG_WEBHOOK_PAYLOADS',
    title: 'Webhook payloads are logged',
    fire: {LogSettings: {EnableWebhookDebugging: true}},
};

export const LOG_TRACE_PROD = {
    code: 'LOG_TRACE_PROD',
    title: 'File logging at trace level',
    fire: {LogSettings: {FileLevel: 'TRACE'}},
    clear: {LogSettings: {FileLevel: 'DEBUG'}},
};

// Internal-only: evaluated and stored, but never returned to the product.
export const PLUGINS_OFF = {
    code: 'PLUGINS_OFF',
    title: 'Plugins disabled',
    fire: {PluginSettings: {Enable: false}},
    clear: {PluginSettings: {Enable: true}},
};

// Never switched on by these specs.
export const PLUGIN_HEALTH_OFF_TITLE = 'Plugin health check disabled';

export async function getLicenseTier(adminClient: Client4) {
    const license = await adminClient.getClientLicenseOld();
    return licenseTier(license.SkuShortName);
}

export async function skipUnlessLicensed(pw: PlaywrightExtended, tier: number) {
    const {adminClient} = await pw.getAdminClient();

    test.skip(
        (await getLicenseTier(adminClient)) < tier,
        tier === ENTERPRISE_TIER
            ? 'Skipping test - running the health check on demand needs an Enterprise or higher license'
            : 'Skipping test - server has no Professional or higher license',
    );
}

// Matches the server's health_check.StaleInProgressAfter: a run with no activity for this long belongs to a
// node that died mid-run, and the next run closes it as failed.
const STALE_RUN_AFTER = 15 * 60 * 1000;

/** Waits for any run already queued or running, so the next run starts from the current config. */
export async function waitForIdleHealthCheck(adminClient: Client4) {
    await expect
        .poll(
            async () => {
                const jobs = await adminClient.getJobsByType('health_check', 0, 10);
                return jobs.filter(
                    (job) =>
                        job.status === 'pending' ||
                        (job.status === 'in_progress' && Date.now() - job.last_activity_at < STALE_RUN_AFTER),
                ).length;
            },
            {timeout: 60000},
        )
        .toBe(0);
}

/** Starts a health check run under the current config and waits for it to succeed. */
export async function runHealthCheck(adminClient: Client4) {
    await waitForIdleHealthCheck(adminClient);
    const job = await adminClient.createJob({type: 'health_check'});
    await expect
        .poll(
            async () => {
                let latest;
                try {
                    latest = await adminClient.getJob(job.id);
                } catch (error) {
                    // Jobs are read from a replica, which may not have the new job yet.
                    if ((error as {status_code?: number}).status_code === 404) {
                        return 'pending';
                    }
                    throw error;
                }
                if (latest.status === 'error' || latest.status === 'canceled') {
                    throw new Error(
                        `Health check run ${job.id} ended as ${latest.status}: ${latest.data?.error ?? ''}`,
                    );
                }
                return latest.status;
            },
            {timeout: 60000},
        )
        .toMatch(/^(success|warning)$/);
}

export function escapeRegExp(text: string) {
    return text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

// The logs query's date layout: ISO 8601 in UTC with a space for the T and the Z.
export function formatLogFilterDate(time: number) {
    return new Date(time).toISOString().replace('T', ' ').replace('Z', ' +00:00');
}

export async function getStoredFinding(adminClient: Client4, code: string) {
    const {findings} = await adminClient.getHealthFindings({muted: 'included'});
    return findings.find((finding) => finding.code === code);
}

export async function getFingerprint(adminClient: Client4, code: string) {
    const finding = await getStoredFinding(adminClient, code);
    expect(finding, `${code} should have a stored finding`).toBeDefined();
    return finding!.fingerprint;
}

/**
 * Saves and restores the config settings mutated by Site health tests, unmutes test findings,
 * and re-runs the health check only when finding-affecting config changed or a test finding is still firing.
 */
export function registerSiteHealthHooks() {
    // The settings the tests switch, saved before each test and restored after it: resetConfig() leaves them alone.
    let savedConfig: ConfigPatch;

    test.beforeEach(async ({pw}) => {
        const {adminClient} = await pw.getAdminClient();
        const {ServiceSettings, LogSettings, PluginSettings, SiteHealthSettings} = await adminClient.getConfig();

        savedConfig = {
            ServiceSettings: {ExtendSessionLengthWithActivity: ServiceSettings.ExtendSessionLengthWithActivity},
            LogSettings: {EnableWebhookDebugging: LogSettings.EnableWebhookDebugging, FileLevel: LogSettings.FileLevel},
            PluginSettings: {Enable: PluginSettings.Enable},
            SiteHealthSettings: {EnableAutomaticChecks: SiteHealthSettings.EnableAutomaticChecks},
        };
    });

    test.afterEach(async ({pw}) => {
        const {adminClient} = await pw.getAdminClient();
        let findingConfigChanged = false;
        try {
            const {ServiceSettings, LogSettings, PluginSettings} = await adminClient.getConfig();
            findingConfigChanged =
                ServiceSettings.ExtendSessionLengthWithActivity !==
                    savedConfig.ServiceSettings?.ExtendSessionLengthWithActivity ||
                LogSettings.EnableWebhookDebugging !== savedConfig.LogSettings?.EnableWebhookDebugging ||
                LogSettings.FileLevel !== savedConfig.LogSettings?.FileLevel ||
                PluginSettings.Enable !== savedConfig.PluginSettings?.Enable;
        } finally {
            await adminClient.patchConfig(savedConfig);
        }

        const tier = await getLicenseTier(adminClient);
        if (tier < PROFESSIONAL_TIER) {
            return;
        }

        // Mutes are stored with the finding and outlive the test.
        const {evaluated_at: evaluatedAt, findings} = await adminClient.getHealthFindings({muted: 'included'});
        const codes = [SESSION_EXTEND_OFF.code, LOG_WEBHOOK_PAYLOADS.code, LOG_TRACE_PROD.code];
        for (const finding of findings.filter(({code, muted_at: mutedAt}) => codes.includes(code) && mutedAt)) {
            await adminClient.unmuteHealthFinding(finding.fingerprint);
        }

        // Resolve what the test switched on, so the next test starts from findings that match the config.
        // Skip the cleanup run when the server was never evaluated or no finding rule was touched.
        const hasFiringTestFinding = findings.some(({code, state}) => codes.includes(code) && state === 'firing');
        if (tier >= ENTERPRISE_TIER && evaluatedAt !== 0 && (findingConfigChanged || hasFiringTestFinding)) {
            await runHealthCheck(adminClient);
        }
    });
}
