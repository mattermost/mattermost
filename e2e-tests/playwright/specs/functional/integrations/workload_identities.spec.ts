// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {generateKeyPairSync, sign} from 'crypto';
import path from 'path';

import {assetPath, expect, test} from '@mattermost/playwright-lib';
import {devices} from '@playwright/test';

/**
 * @objective Verify the end-to-end Workload Identities admin flow:
 *  - Add a trusted OIDC issuer in System Console > Workload Identities > Trusted Issuers
 *  - Create a workload identity with an inline bot (no static token) under Integrations > Workload Identities
 *  - Add a federated OIDC authentication method
 *  - Adopt an unmanaged incoming webhook, verify "Legacy URL still active", and rotate it
 */
test('manages trusted issuers, inline bot identities, federated methods, and adopted webhooks', {tag: '@integrations'}, async ({pw}) => {
    await pw.ensureFeatureFlag('WorkloadIdentities', true);

    const {adminUser, adminClient, team} = await pw.initSetup();
    const channel = await adminClient.getChannelByName(team.id, 'town-square');
    const hook = await adminClient.createIncomingWebhook({
        channel_id: channel.id,
        display_name: 'Legacy Deploy Hook',
        description: 'Pre-existing webhook for adoption test',
    });

    // Clean up any pre-existing GitHub Actions issuer from prior runs against a shared dev server
    const existingIssuers = await adminClient.doFetch<Array<{id: string; issuer_url: string}>>(
        `${adminClient.getBaseRoute()}/workload_identities/issuers`,
        {method: 'get'},
    );
    for (const iss of existingIssuers || []) {
        if (iss.issuer_url === 'https://token.actions.githubusercontent.com') {
            await adminClient.doFetch(`${adminClient.getBaseRoute()}/workload_identities/issuers/${iss.id}`, {method: 'delete'}).catch(() => {});
        }
    }

    const {page} = await pw.testBrowser.login(adminUser);

    // 1. Add trusted issuer in System Console > Integrations > Trusted Issuers
    await page.goto('/admin_console/integrations/workload_issuers');
    await page.getByTestId('wi-add-issuer').click();
    await page.getByTestId('wi-template-github_actions').click();
    await page.getByTestId('wi-issuer-name').fill('GitHub Actions E2E');
    await page.getByTestId('wi-issuer-save').click();
    await expect(page.getByTestId('wi-issuers-table')).toContainText('https://token.actions.githubusercontent.com');

    // 2. Open Integrations > Workload Identities and create an identity with a new bot inline
    await page.goto(`/${team.name}/integrations/workload_identities`);
    await page.getByTestId('wi-add-identity').click();
    const suffix = pw.random.id();
    const botUsername = `wi-bot-${suffix}`;
    let createdIdentityId = '';
    try {
        await page.getByTestId('wi-identity-name').fill(`CI Bot ${suffix}`);
        await page.getByTestId('wi-bot-username').fill(botUsername);
        await page.getByTestId('wi-identity-save').click();

        await expect(page.getByTestId('wi-page')).toContainText(`CI Bot ${suffix}`);
        await expect(page.getByTestId('wi-page')).toContainText(`@${botUsername}`);
        await expect(page.getByTestId('wi-page')).toContainText('Workload identity only');

        const urlMatch = page.url().match(/workload_identities\/([a-z0-9]+)/);
        if (urlMatch) {
            createdIdentityId = urlMatch[1];
        }

        // 3. Add a federated OIDC method pointing at the trusted issuer (verifying dropdown default initialization)
        await page.getByTestId('wi-add-method').click();
        await page.getByTestId('wi-method-name').fill('GitHub Main Branch');
        await page.getByRole('textbox', {name: 'Organization'}).fill('acme');
        await page.getByRole('textbox', {name: 'Repository'}).fill('app');
        await page.getByRole('textbox', {name: 'Environment, branch, or tag'}).fill('production');
        await page.getByTestId('wi-method-save').click();
        await expect(page.getByTestId('wi-methods-table')).toContainText('GitHub Main Branch');

        // 4. Adopt the unmanaged incoming webhook and verify "Legacy URL still active"
        await page.getByRole('radio', {name: 'Adopt existing'}).click();
        await page.getByTestId('wi-adopt-webhook-submit').click();
        await expect(page.getByTestId('wi-bindings-table')).toContainText('Legacy Deploy Hook');
        await expect(page.getByTestId('wi-bindings-table')).toContainText('Legacy URL still active');

        // Guardrail: raw webhook ID must never appear in the DOM
        const bodyText = await page.locator('body').innerText();
        expect(bodyText).not.toContain(hook.id);

        // 5. Rotate the adopted webhook to disable the legacy /hooks/{id} URL
        const rotateBtn = page.locator('[data-testid^="wi-rotate-binding-"]').first();
        await rotateBtn.click();
        await page.locator('#confirmModalButton').click();
        await expect(page.getByTestId('wi-bindings-table')).toContainText('Legacy URL disabled');
    } finally {
        if (createdIdentityId) {
            await adminClient.doFetch(`${adminClient.getBaseRoute()}/workload_identities/identities/${createdIdentityId}`, {method: 'delete'}).catch(() => {});
        }
        await adminClient.doFetch(`${adminClient.getBaseRoute()}/hooks/incoming/${hook.id}`, {method: 'delete'}).catch(() => {});
    }
});

/**
 * @objective Verify the full creation wizard, custom OIDC audiences (exact & glob pattern),
 *  inline claims/token tester, bot avatar & memberships panel, system-bot reservation,
 *  and Integrations Experimental tag with zero runtime errors.
 */
test('wizard OIDC custom audiences, inline testing, bot memberships, and system-bot reservation', {tag: '@integrations'}, async ({pw}) => {
    await pw.ensureFeatureFlag('WorkloadIdentities', true);

    const {adminUser, adminClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const createdIdentityIds: string[] = [];
    const createdChannelIds: string[] = [];

    // Ensure a GitHub Actions trusted issuer exists
    const existingIssuers = await adminClient.doFetch<Array<{id: string; issuer_url: string; name: string}>>(
        `${adminClient.getBaseRoute()}/workload_identities/issuers`,
        {method: 'get'},
    );
    let createdIssuerId = '';
    if (!(existingIssuers || []).some((iss) => iss.issuer_url === 'https://token.actions.githubusercontent.com')) {
        const iss = await adminClient.doFetch<{id: string}>(
            `${adminClient.getBaseRoute()}/workload_identities/issuers`,
            {
                method: 'post',
                body: JSON.stringify({
                    name: 'GitHub Actions',
                    template: 'github_actions',
                    issuer_url: 'https://token.actions.githubusercontent.com',
                    key_source_type: 'discovery',
                    enabled: true,
                }),
            },
        );
        createdIssuerId = iss.id;
    }

    const extraChannel = await adminClient.createChannel({
        team_id: team.id,
        name: `wi-ch-${suffix}`,
        display_name: `WI Channel ${suffix}`,
        type: 'O',
    } as any);
    createdChannelIds.push(extraChannel.id);

    const {page} = await pw.testBrowser.login(adminUser);
    const pageErrors: string[] = [];
    page.on('pageerror', (err) => pageErrors.push(err.message));

    try {
        // 1. Integrations page shows Workload Identities with Experimental tag
        await page.goto(`/${team.name}/integrations`);
        await expect(page.getByRole('link', {name: /Workload Identities Experimental/})).toBeVisible();

        // 2. System-bot reservation: API rejects creating identity with reserved bot username
        await expect(adminClient.doFetch(
            `${adminClient.getBaseRoute()}/workload_identities/identities`,
            {
                method: 'post',
                body: JSON.stringify({
                    name: `Reserved Bot Attempt ${suffix}`,
                    create_bot: {username: 'system-bot', display_name: 'Fake System'},
                }),
            },
        )).rejects.toThrow();

        // 3. Open Add Identity wizard and exercise inline OIDC + Custom audience + glob pattern + inline tester + webhook
        await page.goto(`/${team.name}/integrations/workload_identities`);
        await page.getByTestId('wi-add-identity').click();

        const botUsername = `wi-wiz-${suffix}`;
        await page.getByTestId('wi-identity-name').fill(`Wizard OIDC ${suffix}`);
        await page.getByTestId('wi-bot-username').fill(botUsername);
        await page.getByTestId('wi-bot-avatar-input').setInputFiles(path.join(assetPath, 'mattermost-icon_128x128.png'));

        // Enable webhook in the Capabilities section
        await page.getByRole('radio', {name: 'Enable webhook'}).click();

        // Select Federated (OIDC) credential in the wizard
        await page.getByRole('radio', {name: 'Federated (OIDC)'}).click();
        await page.getByRole('textbox', {name: 'Organization'}).fill('acme');
        await page.getByRole('textbox', {name: 'Repository'}).fill('deploy');
        await page.getByRole('textbox', {name: 'Environment, branch, or tag'}).fill('production');

        // Live trust rules preview appears
        await expect(page.getByTestId('wi-trust-rules')).toBeVisible();

        // Open Advanced -> click Custom audience (must NOT crash!)
        await page.getByTestId('wi-oidc-advanced').click();
        await page.getByRole('radio', {name: 'Custom'}).click();
        expect(pageErrors).toEqual([]);

        // Switch audience match to Glob pattern, add two patterns, remove one
        await page.getByRole('combobox', {name: 'Audience match'}).click();
        await page.getByRole('option', {name: 'Glob pattern'}).click();
        await page.getByRole('textbox', {name: 'Allowed audiences'}).fill('api://mattermost-*');
        await page.getByTestId('wi-audience-add').click();
        await page.getByRole('textbox', {name: 'Allowed audiences'}).fill('https://*.example.com/hooks');
        await page.getByTestId('wi-audience-add').click();
        await expect(page.getByTestId('wi-trust-rules')).toContainText('matches one of');
        await expect(page.getByTestId('wi-trust-rules')).toContainText('api://mattermost-*');

        await page.getByRole('button', {name: 'Remove https://*.example.com/hooks'}).click();
        await expect(page.getByTestId('wi-trust-rules')).toContainText('matches');
        await expect(page.getByTestId('wi-trust-rules')).not.toContainText('https://*.example.com/hooks');

        // Open Test configuration -> Sample claims pass & fail + Paste token mode
        await page.getByTestId('wi-oidc-tester').click();
        await page.getByRole('textbox', {name: 'Sample subject (sub)'}).fill('repo:acme/deploy:environment:production');
        await page.getByRole('textbox', {name: 'Sample audience (aud)'}).fill('api://mattermost-prod');
        await expect(page.getByTestId('wi-test-results')).toContainText('Token matched all rules.');

        await page.getByRole('textbox', {name: 'Sample audience (aud)'}).fill('https://wrong.example.com');
        await expect(page.getByTestId('wi-test-results')).toContainText('Token did not match.');
        await expect(page.getByTestId('wi-test-results')).toContainText('Expected: api://mattermost-*');

        await page.getByRole('radio', {name: 'Paste token'}).click();
        await page.getByRole('textbox', {name: 'Sample JWT'}).fill('not-a-jwt');
        await page.getByTestId('wi-test-run-token').click();
        await expect(page.getByTestId('wi-test-results')).toContainText('Token did not match.');
        expect(pageErrors).toEqual([]);

        // Save the identity; the avatar uploads right after creation
        const avatarUpload = page.waitForResponse((res) => res.request().method() === 'POST' && /\/api\/v4\/users\/[^/]+\/image$/.test(res.url()));
        await page.getByTestId('wi-identity-save').click();
        expect((await avatarUpload).status()).toBe(200);
        await expect(page.getByTestId('wi-page')).toContainText(`Wizard OIDC ${suffix}`);
        await expect(page.getByTestId('wi-methods-table')).toContainText('GitHub Actions');
        await expect(page.getByTestId('wi-bindings-table')).toBeVisible();

        // Capture created identity ID from URL for cleanup
        const urlMatch = page.url().match(/workload_identities\/([a-z0-9]+)/);
        if (urlMatch) {
            createdIdentityIds.push(urlMatch[1]);
        }

        // 4. Bot Memberships panel: add bot to channel, then remove it
        await expect(page.getByText('Teams & channels')).toBeVisible();
        await page.getByTestId('wi-membership-add-channel').click();
        const removeButton = page.getByRole('button', {name: /^Remove /}).first();
        await expect(removeButton).toBeVisible();
        const removeLabel = await removeButton.getAttribute('aria-label');
        await removeButton.click();
        await expect(page.getByRole('button', {name: removeLabel || ''})).toHaveCount(0);

        // 5. Add Method page: add a second OIDC method with Custom exact audience
        await page.getByTestId('wi-add-method').click();
        await page.getByTestId('wi-method-name').fill('Custom Exact Audience');
        await page.getByRole('textbox', {name: 'Organization'}).fill('acme');
        await page.getByRole('textbox', {name: 'Repository'}).fill('deploy');
        await page.getByRole('textbox', {name: 'Environment, branch, or tag'}).fill('staging');
        await page.getByTestId('wi-oidc-advanced').click();
        await page.getByRole('radio', {name: 'Custom'}).click();
        await page.getByRole('textbox', {name: 'Allowed audiences'}).fill('https://ci.acme.internal');
        await page.getByTestId('wi-audience-add').click();
        await page.getByTestId('wi-method-save').click();
        await expect(page.getByTestId('wi-methods-table')).toContainText('Custom Exact Audience');

        // 6. Unmanaged tab hides system bots by default and reveals on toggle
        await page.goto(`/${team.name}/integrations/workload_identities`);
        await page.getByRole('tab', {name: /Unmanaged/}).click();
        await expect(page.getByTestId('wi-show-system-bots')).toBeVisible();
        await expect(page.getByTestId('wi-show-system-bots')).not.toBeChecked();

        expect(pageErrors).toEqual([]);
    } finally {
        for (const id of createdIdentityIds) {
            await adminClient.doFetch(`${adminClient.getBaseRoute()}/workload_identities/identities/${id}`, {method: 'delete'}).catch(() => {});
        }
        for (const chId of createdChannelIds) {
            await adminClient.deleteChannel(chId).catch(() => {});
        }
        if (createdIssuerId) {
            await adminClient.doFetch(`${adminClient.getBaseRoute()}/workload_identities/issuers/${createdIssuerId}`, {method: 'delete'}).catch(() => {});
        }
    }
});

/**
 * @objective Verify owner deactivation lifecycle:
 *  - 1 of 2 owners deactivated -> identity transitions to degraded (warning), remaining owner gets a System Bot DM,
 *    and System Console > Integrations > Workload Identities highlights it in the warning banner & filter
 *  - Both owners deactivated -> identity transitions to suspended (disabled)
 */
test('warns remaining owner on one owner deactivation and suspends when all owners deactivate', {tag: '@integrations'}, async ({pw}) => {
    await pw.ensureFeatureFlag('WorkloadIdentities', true);

    const {adminUser, adminClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const ownerAPassword = `OwnerA-${suffix}-Pass!123`;
    const ownerBPassword = `OwnerB-${suffix}-Pass!123`;
    const ownerA = await adminClient.createUser({
        email: `wi-ownera-${suffix}@example.com`,
        username: `wi-ownera-${suffix}`,
        password: ownerAPassword,
    } as any);
    const ownerB = await adminClient.createUser({
        email: `wi-ownerb-${suffix}@example.com`,
        username: `wi-ownerb-${suffix}`,
        password: ownerBPassword,
    } as any);
    ownerB.password = ownerBPassword;
    await adminClient.addToTeam(team.id, ownerA.id);
    await adminClient.addToTeam(team.id, ownerB.id);

    const identityName = `Owner Lifecycle ${suffix}`;
    const created = await adminClient.doFetch<{id: string; name: string; status: string}>(
        `${adminClient.getBaseRoute()}/workload_identities/identities`,
        {
            method: 'post',
            body: JSON.stringify({
                name: identityName,
                owner_ids: [ownerA.id, ownerB.id],
                create_bot: {
                    username: `wi-owner-bot-${suffix}`,
                    display_name: `Owner Bot ${suffix}`,
                },
            }),
        },
    );
    expect(created.status).toBe('active');

    // 1. Deactivate ownerA -> warning (degraded) state + DM to remaining ownerB
    await adminClient.updateUserActive(ownerA.id, false);

    const afterOne = await adminClient.doFetch<{status: string; status_reason: string}>(
        `${adminClient.getBaseRoute()}/workload_identities/identities/${created.id}`,
        {method: 'get'},
    );
    expect(afterOne.status).toBe('degraded');
    expect(afterOne.status_reason).toContain('1 of 2 owners active');

    // Verify ownerB received a System Bot DM warning
    const {client: ownerBClient} = await pw.makeClient(ownerB);
    const ownerBChannels = await ownerBClient.getChannels(team.id);
    const dmChannels = (await ownerBClient.getMyChannels(team.id)).filter((c) => c.type === 'D');
    expect(ownerBChannels.length).toBeGreaterThan(0);
    let foundWarningDM = false;
    for (const dm of dmChannels) {
        const posts = await ownerBClient.getPosts(dm.id);
        if (Object.values(posts.posts || {}).some((p) => p.message.includes(identityName) && p.message.includes('warning (degraded)'))) {
            foundWarningDM = true;
            break;
        }
    }
    expect(foundWarningDM).toBe(true);

    // 2. Verify System Console Admin UI displays the warning banner, filter, and owner ratio
    const {page} = await pw.testBrowser.login(adminUser);
    await page.goto('/admin_console/integrations/workload_identities');
    await expect(page.getByTestId('wi-attention-banner')).toBeVisible();
    await page.getByRole('tab', {name: /Needs attention/}).click();
    await expect(page.getByTestId('wi-identities-table')).toContainText(identityName);
    await expect(page.getByTestId('wi-identities-table')).toContainText('1/2');
    await expect(page.getByTestId('wi-identities-table')).toContainText('1 of 2 owners active');

    // 3. Deactivate ownerB (both owners deactivated) -> suspended (disabled)
    try {
        await adminClient.updateUserActive(ownerB.id, false);
        const afterBoth = await adminClient.doFetch<{status: string; status_reason: string}>(
            `${adminClient.getBaseRoute()}/workload_identities/identities/${created.id}`,
            {method: 'get'},
        );
        expect(afterBoth.status).toBe('suspended');
        expect(afterBoth.status_reason).toContain('No active owner');
    } finally {
        await adminClient.doFetch(`${adminClient.getBaseRoute()}/workload_identities/identities/${created.id}`, {method: 'delete'}).catch(() => {});
    }
});

const base64url = (value: object | string) => Buffer.from(typeof value === 'string' ? value : JSON.stringify(value)).toString('base64url');

/**
 * @objective Verify the inline tester accepts a JWT signed by a trusted issuer's uploaded key and rejects a tampered one.
 */
test('inline tester accepts a validly signed JWT and rejects a tampered one', {tag: '@integrations'}, async ({pw}) => {
    await pw.ensureFeatureFlag('WorkloadIdentities', true);

    const {adminUser, adminClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const subject = `repo:acme/signed-${suffix}:environment:production`;
    const issuerUrl = `https://wi-e2e-${suffix}.example.com`;
    const kid = `kid-${suffix}`;

    const {publicKey, privateKey} = generateKeyPairSync('rsa', {modulusLength: 2048});
    const jwk = {...publicKey.export({format: 'jwk'}), kid, alg: 'RS256', use: 'sig'};
    const issuer = await adminClient.doFetch<{id: string}>(
        `${adminClient.getBaseRoute()}/workload_identities/issuers`,
        {
            method: 'post',
            body: JSON.stringify({
                name: `E2E Signed ${suffix}`,
                template: 'generic_oidc',
                issuer_url: issuerUrl,
                key_source_type: 'uploaded',
                uploaded_jwks: JSON.stringify({keys: [jwk]}),
                allowed_algs: ['RS256'],
                enabled: true,
            }),
        },
    );

    const {page} = await pw.testBrowser.login(adminUser);
    try {
        await page.goto(`/${team.name}/integrations/workload_identities`);
        await page.getByTestId('wi-add-identity').click();
        await page.getByTestId('wi-identity-name').fill(`Signed JWT ${suffix}`);
        await page.getByTestId('wi-bot-username').fill(`wi-jwt-${suffix}`);
        await page.getByRole('radio', {name: 'Federated (OIDC)'}).click();
        const issuerCard = page.getByTestId(`wi-oidc-issuer-card-${issuer.id}`);
        if (await issuerCard.count()) {
            await issuerCard.click();
        } else {
            await page.getByTestId('wi-method-issuer').selectOption(issuer.id);
        }
        await page.getByRole('textbox', {name: 'Subject', exact: true}).fill(subject);

        // Default audience is the site URL (the browser origin in this environment)
        const audience = new URL(page.url()).origin;
        const now = Math.floor(Date.now() / 1000);
        const payload = {iss: issuerUrl, aud: audience, sub: subject, iat: now, exp: now + 600};
        const signingInput = `${base64url({alg: 'RS256', typ: 'JWT', kid})}.${base64url(payload)}`;
        const signature = sign('sha256', Buffer.from(signingInput), privateKey).toString('base64url');
        const token = `${signingInput}.${signature}`;
        const corrupted = `${signature[0] === 'A' ? 'B' : 'A'}${signature.slice(1)}`;
        const tampered = `${signingInput}.${corrupted}`;

        await page.getByTestId('wi-oidc-tester').click();
        await page.getByRole('radio', {name: 'Paste token'}).click();

        await page.getByRole('textbox', {name: 'Sample JWT'}).fill(token);
        await page.getByTestId('wi-test-run-token').click();
        await expect(page.getByTestId('wi-test-results')).toContainText('Token matched all rules.');

        await page.getByRole('textbox', {name: 'Sample JWT'}).fill(tampered);
        await page.getByTestId('wi-test-run-token').click();
        await expect(page.getByTestId('wi-test-results')).toContainText('Token did not match.');
    } finally {
        await adminClient.doFetch(`${adminClient.getBaseRoute()}/workload_identities/issuers/${issuer.id}`, {method: 'delete'}).catch(() => {});
    }
});

test.describe('phone viewport', () => {
    test.use({
        viewport: devices['Pixel 5'].viewport,
        userAgent: devices['Pixel 5'].userAgent,
        deviceScaleFactor: devices['Pixel 5'].deviceScaleFactor,
        isMobile: true,
        hasTouch: true,
    });

    /**
     * @objective Verify custom audiences work on a phone with touch input, and a wildcard-only pattern
     *  is rejected inline and clears once removed.
     */
    test('custom audience on a phone: add, reject wildcard-only pattern, recover', {tag: '@integrations'}, async ({pw}) => {
        await pw.ensureFeatureFlag('WorkloadIdentities', true);

        const {adminUser, team} = await pw.initSetup();
        const {page} = await pw.testBrowser.login(adminUser);
        const pageErrors: string[] = [];
        page.on('pageerror', (err) => pageErrors.push(err.message));

        await page.goto(`/${team.name}/integrations/workload_identities`);
        await page.getByTestId('wi-add-identity').tap();
        await page.getByTestId('wi-identity-name').fill(`Phone Custom ${pw.random.id()}`);
        await page.getByTestId('wi-bot-username').fill(`wi-phone-${pw.random.id()}`);
        await page.getByRole('radio', {name: 'Federated (OIDC)'}).tap();
        await page.getByRole('textbox', {name: 'Organization'}).fill('acme');
        await page.getByRole('textbox', {name: 'Repository'}).fill('deploy');
        await page.getByRole('textbox', {name: 'Environment, branch, or tag'}).fill('production');

        await page.getByTestId('wi-oidc-advanced').tap();
        await page.getByRole('radio', {name: 'Custom'}).tap();
        expect(pageErrors).toEqual([]);

        await page.getByRole('combobox', {name: 'Audience match'}).tap();
        await page.getByRole('option', {name: 'Glob pattern'}).tap();
        await page.getByRole('textbox', {name: 'Allowed audiences'}).fill('*');
        await page.getByTestId('wi-audience-add').tap();
        await expect(page.getByText('cannot consist only of wildcards')).toBeVisible();

        await page.getByRole('button', {name: 'Remove *'}).tap();
        await expect(page.getByText('cannot consist only of wildcards')).toHaveCount(0);

        await page.getByRole('textbox', {name: 'Allowed audiences'}).fill('api://mattermost-*');
        await page.getByTestId('wi-audience-add').tap();
        await expect(page.getByTestId('wi-trust-rules')).toContainText('api://mattermost-*');
        expect(pageErrors).toEqual([]);
    });
});
