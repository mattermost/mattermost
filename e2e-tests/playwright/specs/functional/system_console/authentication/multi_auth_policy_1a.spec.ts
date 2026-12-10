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
});
