// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import {permissionCheckboxIds} from './permission_checkboxes';
import SearchableList from './searchable_list';

/**
 * System Console -> User Management -> Channels (the list of channels)
 */
export default class ChannelsList extends SearchableList {
    readonly container: Locator;

    readonly searchInput: Locator;
    readonly editButton: Locator;
    readonly rows: Locator;
    readonly dataGrid: Locator;
    readonly clearSearchButton: Locator;
    readonly channelNames: Locator;
    readonly footer: Locator;
    readonly nextPageButton: Locator;

    constructor(container: Locator) {
        super();
        this.container = container;

        this.searchInput = container.getByTestId('searchInput');
        this.editButton = container.getByText('Edit', {exact: true});
        this.rows = container.getByTestId('dataGrid-rows').locator(':scope > *');
        this.dataGrid = container.locator('.DataGrid').first();
        this.clearSearchButton = container.getByTestId('clear-search');
        this.channelNames = container.getByTestId('channel-display-name');
        this.footer = container.locator('.DataGrid_footer');
        this.nextPageButton = container.locator('.DataGrid_footer .next');
    }

    async goto() {
        await this.container.page().goto('/admin_console/user_management/channels');
    }

    /** The cell showing the channel's display name. */
    channelName(displayName: string): Locator {
        return this.container.getByText(displayName, {exact: true});
    }

    /** The icon marking an archived channel. */
    archiveIcon(channelName: string): Locator {
        return this.container.getByTestId(`${channelName}-archive-icon`);
    }

    /** The row of the channel with that display name. */
    row(displayName: string): Locator {
        return this.rows.filter({hasText: displayName}).first();
    }

    /** The team name shown in a channel row. */
    teamNameOfRow(row: Locator): Locator {
        return row.locator('.group-description').first();
    }

    /** Opens the channel configuration by clicking the name in a channel row. */
    async openRow(row: Locator) {
        await row.getByTestId('channel-display-name').click();
    }

    /** Channel name cells of the list that show the given display name. */
    channelNamed(displayName: string): Locator {
        return this.channelNames.filter({hasText: displayName});
    }

    /** The Edit link of the channel with the given name. */
    editLink(channelName: string): Locator {
        return this.container.getByTestId(`${channelName}edit`);
    }

    /** Searches the list for the channel (by its display name) and opens its configuration page through its Edit link. */
    async openChannelByEditLink(channelName: string, displayName: string) {
        await this.search(displayName);
        await this.editLink(channelName).click();
    }

    /** Searches the list for the channel and opens its configuration page. */
    async openChannelConfig(channelName: string) {
        await this.search(channelName);
        await this.editButton.click();
        await expect(this.container.getByTestId(permissionCheckboxIds.CREATE_POSTS_MEMBERS)).toBeVisible();
    }
}
