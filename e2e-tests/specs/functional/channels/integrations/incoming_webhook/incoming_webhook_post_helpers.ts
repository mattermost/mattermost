// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';

import {patchConfigWithRestore} from '@mattermost/playwright-lib';

/**
 * Sets the username/icon override settings and returns a function that restores the values found.
 */
export async function setPostOverrides(adminClient: Client4, enableUsername: boolean, enableIcon: boolean) {
    return patchConfigWithRestore(adminClient, {
        ServiceSettings: {EnablePostUsernameOverride: enableUsername, EnablePostIconOverride: enableIcon},
    });
}
