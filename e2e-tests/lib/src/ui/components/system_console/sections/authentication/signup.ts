// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

/**
 * System Console -> Authentication -> Signup
 */
export default class SignupSettings {
    readonly container: Locator;

    readonly invalidateEmailInvitesButton: Locator;
    readonly invalidateEmailInvitesSuccessMessage: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.invalidateEmailInvitesButton = container
            .locator('#InvalidateEmailInvitesButton')
            .getByText('Invalidate pending email invites');
        this.invalidateEmailInvitesSuccessMessage = container.getByText(
            'Pending email invitations invalidated successfully',
        );
    }
}
