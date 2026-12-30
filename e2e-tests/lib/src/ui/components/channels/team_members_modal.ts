// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import {moreModalNames, moreModalRows} from './more_modal';

export default class TeamMembersModal {
    readonly container: Locator;

    readonly searchInput;
    readonly closeButton;
    readonly totalCount;
    readonly rows;
    readonly userDetails;
    readonly userNames;
    readonly nextButton;
    readonly previousButton;
    readonly noUsersFound;
    readonly invitePeopleButton;
    readonly removeFromTeamItem;

    constructor(container: Locator) {
        this.container = container;

        this.searchInput = container.locator('#searchUsersInput');
        this.closeButton = container.getByRole('button', {name: 'Close'});
        this.totalCount = container.locator('#searchableUserListTotal');
        this.rows = moreModalRows(container);
        this.userDetails = container.getByTestId('userListItemDetails');
        this.userNames = moreModalNames(this.userDetails);
        this.nextButton = container.locator('#searchableUserListNextBtn');
        this.previousButton = container.locator('#searchableUserListPrevBtn');
        this.noUsersFound = container.getByTestId('noUsersFound');
        // Looked up on the whole page, like the check that no Invite People button is offered at all
        this.invitePeopleButton = container.page().locator('#invitePeople');
        this.removeFromTeamItem = container.page().locator('#removeFromTeam');
    }

    /** The list entry of a user in the members list. */
    userItem(username: string) {
        return this.userDetails.filter({hasText: username});
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async close() {
        await this.closeButton.click();
    }

    /** The role dropdown button of a member row (shows "Member" / "Team Admin"). */
    memberDropdown(username: string): Locator {
        return this.container.locator(`#teamMembersDropdown_${username}`);
    }

    /** The "@username" text of a member row. */
    userText(username: string): Locator {
        return this.container.getByText(`@${username}`);
    }

    /** An item of the opened member role dropdown, e.g. "Make Team Admin" or "Remove from Team". */
    memberMenuItem(name: string): Locator {
        return this.container.page().getByRole('menuitem', {name});
    }

    /**
     * Removes a member from the team through the "Remove from Team" item of their dropdown. The member list re-renders
     * while a search settles and closes an open menu, so opening it is retried.
     */
    async removeMemberFromTeam(username: string) {
        await expect(async () => {
            await this.memberDropdown(username).click({timeout: 3000});
            await this.removeFromTeamItem.click({timeout: 3000});
        }).toPass();
    }
}
