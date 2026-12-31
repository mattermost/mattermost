// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import MembersBlock from './members_block';

/**
 * System Console -> User Management -> Teams (the list and the team configuration page)
 */
export default class Teams {
    readonly container: Locator;

    readonly listHeading: Locator;
    readonly membersBlock: MembersBlock;

    constructor(container: Locator) {
        this.container = container;

        this.listHeading = container.getByText('Mattermost Teams', {exact: true}).first();
        this.membersBlock = new MembersBlock(container, 'team');
    }

    /** Opens the team configuration page. */
    async goto(teamId: string) {
        await this.container.page().goto(`/admin_console/user_management/teams/${teamId}`);
    }

    /** Opens a team URL that does not exist, which falls back to the teams listing. */
    async gotoInvalid() {
        await this.container.page().goto('/admin_console/user_management/teams/invalid');
    }
}
