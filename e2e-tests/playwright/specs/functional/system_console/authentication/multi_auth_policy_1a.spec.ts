// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

test.describe('Release 1A Multi-Auth Policy E2E (E5, E6, E7, E8, E9)', () => {
    test('E5/E7: Authentication Policies list, Sign-in Log API and CSV export', async ({pw}) => {
        await pw.ensureFeatureFlag('MultiAuthPolicy', true);
        const {adminClient} = await pw.getAdminClient();
        const headers = {Authorization: `Bearer ${adminClient.getToken()}`};

        const policiesRes = await fetch(`${adminClient.getUrl()}/api/v4/authentication_policies`, {headers});
        expect(policiesRes.status).toBe(200);
        const policies = await policiesRes.json();
        expect(Array.isArray(policies)).toBe(true);
        expect(policies.some((p: any) => p.built_in === 'default')).toBe(true);

        const logRes = await fetch(`${adminClient.getUrl()}/api/v4/auth/signin_log`, {headers});
        expect(logRes.status).toBe(200);
        const events = await logRes.json();
        expect(Array.isArray(events)).toBe(true);

        const csvRes = await fetch(`${adminClient.getUrl()}/api/v4/auth/signin_log?format=csv`, {headers});
        expect(csvRes.status).toBe(200);
        expect(csvRes.headers.get('content-type')).toContain('text/csv');
    });

    test('E9: Session Policies built-ins exist and copied_settings reports status', async ({pw}) => {
        await pw.ensureFeatureFlag('MultiAuthPolicy', true);
        const {adminClient} = await pw.getAdminClient();
        const headers = {Authorization: `Bearer ${adminClient.getToken()}`};

        const spRes = await fetch(`${adminClient.getUrl()}/api/v4/session_policies`, {headers});
        expect(spRes.status).toBe(200);
        const sessionPolicies = await spRes.json();
        expect(sessionPolicies.some((p: any) => p.built_in === 'default')).toBe(true);
        expect(sessionPolicies.some((p: any) => p.built_in === 'sso')).toBe(true);

        const copiedRes = await fetch(`${adminClient.getUrl()}/api/v4/config/copied_settings`, {headers});
        expect(copiedRes.status).toBe(200);
        const copied = await copiedRes.json();
        expect(Array.isArray(copied.copied_keys)).toBe(true);
    });

    test('a policy for one role refuses that role at the login page and is named in the Sign-in Log', async ({
        pw,
        page,
    }) => {
        await pw.ensureFeatureFlag('MultiAuthPolicy', true);
        await pw.ensureLicense();
        await pw.skipIfNoLicense();

        const {adminUser, adminClient, team} = await pw.initSetup();
        const manager = await pw.createNewUserProfile(adminClient);
        const member = await pw.createNewUserProfile(adminClient);
        await adminClient.updateUserRoles(manager.id, 'system_user system_manager');
        await adminClient.addToTeam(team.id, manager.id);
        await adminClient.addToTeam(team.id, member.id);

        const url = `${adminClient.getUrl()}/api/v4/authentication_policies`;
        const headers = {Authorization: `Bearer ${adminClient.getToken()}`};

        // # Refuse browser sign-ins of system managers
        const name = `No browser for managers ${pw.random.id()}`;
        const created = await fetch(url, {
            method: 'POST',
            headers,
            body: JSON.stringify({
                name,
                mode: 'enforced',
                who: '"system_manager" in user.roles',
                extra_conditions: [{expression: 'signin.client == "web"', outcome: 'refuse'}],
                mfa_required: false,
                allowed_provider_ids: ['email'],
            }),
        });
        expect(created.status).toBe(201);
        const policy = await created.json();

        try {
            // * Verify the manager stays on the login page and sees why
            await pw.hasSeenLandingPage();
            await pw.loginPage.goto();
            await pw.loginPage.submitCredentials(manager.username, manager.password);
            await expect(
                page.getByText('Your organization does not allow signing in from this network or app.'),
            ).toBeVisible();
            await pw.loginPage.expectOnLoginPage();

            // * Verify a user without the role signs in from the same page
            await pw.loginPage.submitCredentials(member.username, member.password);
            await pw.loginPage.expectNotOnLoginPage();

            // * Verify the Sign-in Log names the policy for the refused sign-in
            const {page: adminPage} = await pw.testBrowser.login(adminUser);
            await adminPage.goto('/admin_console/authentication/sign_in_log');
            await expect(adminPage.getByRole('row').filter({hasText: manager.username})).toContainText(name);
        } finally {
            await fetch(`${url}/${policy.id}`, {method: 'DELETE', headers});
        }
    });
});
