// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import {moreModalRows} from './more_modal';

export default class BrowseChannelsModal {
    readonly container: Locator;

    readonly createNewChannelButton: Locator;
    readonly hideArchivedCheckbox: Locator;
    readonly hideJoinedCheckbox: Locator;
    readonly searchInput: Locator;

    readonly results: Locator;
    readonly noResultsMessage: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.createNewChannelButton = container.getByRole('button', {name: 'Create New Channel'});
        this.hideArchivedCheckbox = container.getByRole('checkbox', {name: 'Hide Archived'});
        this.hideJoinedCheckbox = container.getByRole('checkbox', {name: 'Hide Joined'});
        this.searchInput = container.getByRole('textbox', {name: 'Search channels'});

        // This role seems incorrect and will likely need to be changed later
        this.results = this.container.getByRole('search');
        this.noResultsMessage = container.getByText('No results for');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    /** The first element of the modal that shows the given channel display name. */
    channelText(displayName: string): Locator {
        return this.container.getByText(displayName).first();
    }

    async toBeDoneLoading() {
        await expect(this.container.getByTestId('loading-screen')).toHaveCount(0);
    }

    async toHaveNResults(count: number) {
        await expect(this.results.locator('[data-testid^="ChannelRow-"]')).toHaveCount(count);
    }

    async fillSearchInput(text: string) {
        await this.searchInput.fill(text);
    }

    async toHaveChannelAsNthResult(channelName: string, index: number) {
        const row = this.results.locator('[data-testid^="ChannelRow-"]').nth(index);

        expect(await row.getAttribute('data-testid')).toEqual(`ChannelRow-${channelName}`);
    }

    getChannelRow(channelDisplayName: string): Locator {
        return moreModalRows(this.results).filter({hasText: channelDisplayName});
    }

    async clickRequestToJoin(channelDisplayName: string) {
        await this.getChannelRow(channelDisplayName).getByText('Request to join').click();
    }

    async clickWithdraw(channelDisplayName: string) {
        await this.getChannelRow(channelDisplayName).getByText('Withdraw', {exact: true}).click();
    }

    async toHaveWithdrawButton(channelDisplayName: string) {
        await expect(this.getChannelRow(channelDisplayName).getByText('Withdraw', {exact: true})).toBeVisible();
    }

    async toHaveRequestToJoinButton(channelDisplayName: string) {
        await expect(this.getChannelRow(channelDisplayName).getByText('Request to join')).toBeVisible();
    }
}
