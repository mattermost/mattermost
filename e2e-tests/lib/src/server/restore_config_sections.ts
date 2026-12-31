// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@playwright/test';
import type {AdminConfig} from '@mattermost/types/config';

import {getAdminClient} from './init';

/**
 * Registers hooks that snapshot the given config sections before each test and write them back after it, so a
 * spec editing settings outside the on-prem config patch (including through the System Console) leaves the server
 * as it found it. Call it at describe or file scope. For a patch made from the test body, prefer
 * patchConfigWithRestore().
 */
export function restoreConfigSectionsAfterEach(sections: Array<keyof AdminConfig>): void {
    let snapshot: Partial<AdminConfig> = {};

    test.beforeEach(async () => {
        const {adminClient} = await getAdminClient();
        const config = await adminClient.getConfig();
        snapshot = Object.fromEntries(sections.map((section) => [section, config[section]]));
    });

    test.afterEach(async () => {
        const {adminClient} = await getAdminClient();
        await adminClient.patchConfig(snapshot);
    });
}
