// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import {moreModalNames} from './more_modal';

export default class AddPeopleToChannelModal {
    readonly container: Locator;

    readonly closeButton;
    readonly addButton;
    readonly alreadyInChannelLabel;
    readonly cancelButton;
    readonly list;
    readonly listItems;
    readonly teamWarningBanner;
    readonly firstResult: Locator;
    readonly userNames: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.closeButton = container.getByRole('button', {name: 'Close'});
        // Exact match, since each selected user gets a "Remove <username>" button and usernames are random.
        this.addButton = container.getByRole('button', {name: 'Add', exact: true});
        this.alreadyInChannelLabel = container.getByText('Already in channel');
        this.cancelButton = container.getByRole('button', {name: 'Cancel'});
        this.list = container.locator('#multiSelectList');
        this.listItems = container.locator('#multiSelectList > *');
        this.teamWarningBanner = container.page().getByTestId('teamWarningBanner');
        this.userNames = moreModalNames(container);
        this.firstResult = container.locator('#multiSelectList > *').first();
    }

    /**
     * Locates the modal's title, "Add people to <channel display name>".
     */
    title(channelDisplayName: string) {
        return this.container.getByText(`Add people to ${channelDisplayName}`);
    }

    /**
     * Closes the modal with the Escape key.
     */
    async closeWithEscape() {
        await this.container.page().keyboard.press('Escape');
    }

    /** The result row of the given user. */
    listItem(username: string): Locator {
        return this.listItems.filter({hasText: username});
    }

    /** Any element of the modal that shows the given text, e.g. a username in the results. */
    text(text: string): Locator {
        return this.container.getByText(text);
    }

    /** Selects the highlighted result with the Enter key. */
    async selectHighlighted() {
        await this.container.page().keyboard.press('Enter');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    /**
     * Types into the auto-focused react-select search input. The input is not a
     * standard textbox, so type via the keyboard once the modal is visible.
     */
    async search(text: string) {
        await this.toBeVisible();
        await this.container.page().keyboard.type(text);
    }
}
