// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

// REMOVE BEFORE MERGE: MultiAuthPolicy is temporarily forced on by 6a5f2dcd36 for SpinWick testing.
test.skip(true, 'REMOVE BEFORE MERGE: MultiAuthPolicy is temporarily forced on for SpinWick testing');

test('MultiAuthPolicy flag off returns 404 on new authentication and session policy routes', async ({pw}) => {
    await pw.ensureFeatureFlag('MultiAuthPolicy', false);
    const {adminClient} = await pw.getAdminClient();

    for (const path of [
        '/api/v4/authentication_policies',
        '/api/v4/session_policies',
        '/api/v4/auth/signin_log',
        '/api/v4/auth/openid/id_token_warnings',
        '/api/v4/config/copied_settings',
    ]) {
        const res = await fetch(`${adminClient.getUrl()}${path}`, {
            headers: {Authorization: `Bearer ${adminClient.getToken()}`},
        });
        expect(res.status, `${path} should answer 404 when MultiAuthPolicy is off`).toBe(404);
    }
});
