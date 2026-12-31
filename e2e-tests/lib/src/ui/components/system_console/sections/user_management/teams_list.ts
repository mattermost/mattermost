// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import SearchableList from './searchable_list';

/**
 * System Console -> User Management -> Teams (list with search and pagination)
 */
export default class TeamsList extends SearchableList {
    readonly container: Locator;

    readonly searchInput: Locator;
    readonly clearSearchButton: Locator;
    readonly teamNames: Locator;
    readonly nextPageButton: Locator;

    constructor(container: Locator) {
        super();
        this.container = container;

        this.searchInput = container.getByPlaceholder('Search');
        this.clearSearchButton = container.getByTestId('clear-search');
        this.teamNames = container.getByTestId('team-display-name');
        this.nextPageButton = container.getByRole('button', {name: 'Next page'});
    }

    async toBeVisible() {
        await expect(this.searchInput).toBeVisible();
    }

    /** Team name cells of the list that show the given display name. */
    teamNamed(displayName: string): Locator {
        return this.teamNames.filter({hasText: displayName});
    }

    /** The Edit link of the team with the given key (the list keys it by display name or name). */
    editLink(teamKey: string): Locator {
        return this.container.getByTestId(`${teamKey}edit`);
    }

    /** The Management column cell (Anyone Can Join / Invite Only) of the team with the given name. */
    managementCell(teamName: string): Locator {
        return this.container.getByTestId(`${teamName}Management`);
    }

    /** Searches the list for the team and opens its configuration page. */
    async openTeam(displayName: string, editKey = displayName) {
        await this.search(displayName);
        await this.editLink(editKey).click();
    }
}
