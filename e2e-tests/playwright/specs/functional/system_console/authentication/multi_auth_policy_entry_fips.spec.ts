// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

test.describe('Release 1A FIPS, Subpath & Entry Licence Matrix (E12)', () => {
    test('@fips @subpath Sign-in Log and built-in Session Policies work on every tier', async ({pw}) => {
        await pw.ensureFeatureFlag('MultiAuthPolicy', true);
        const {adminClient} = await pw.getAdminClient();
        const headers = {Authorization: `Bearer ${adminClient.getToken()}`};

        const spRes = await fetch(`${adminClient.getUrl()}/api/v4/session_policies`, {headers});
        expect(spRes.status).toBe(200);

        const logRes = await fetch(`${adminClient.getUrl()}/api/v4/auth/signin_log`, {headers});
        expect(logRes.status).toBe(200);

        const oidcRes = await fetch(`${adminClient.getUrl()}/api/v4/auth/openid/id_token_warnings`, {headers});
        expect(oidcRes.status).toBe(200);
    });
});
