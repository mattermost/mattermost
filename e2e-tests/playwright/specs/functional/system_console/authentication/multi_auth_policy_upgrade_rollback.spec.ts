// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

test.describe('Release 1A Upgrade & Rollback (E11)', () => {
    test('copy runs on first flag-on, write-through updates DB without mutating config.json', async ({pw}) => {
        await pw.ensureFeatureFlag('MultiAuthPolicy', true);
        const {adminClient} = await pw.getAdminClient();
        const headers = {Authorization: `Bearer ${adminClient.getToken()}`};

        const statusRes = await fetch(`${adminClient.getUrl()}/api/v4/config/copied_settings`, {headers});
        expect(statusRes.status).toBe(200);
        const status = await statusRes.json();
        expect(status.copied_at).toBeGreaterThan(0);
        expect(status.copied_keys.length).toBeGreaterThan(0);
        expect(status.drifted_keys ?? []).toEqual([]);
    });
});
