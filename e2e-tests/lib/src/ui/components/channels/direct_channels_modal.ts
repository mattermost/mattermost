// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {UserProfile} from '@mattermost/types/users';
import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import {moreModalNames} from './more_modal';

import {escapeRegExp} from '@/util';

export default class DirectChannelsModal {
    readonly container;

    readonly goButton;
    readonly closeButton;
    readonly results;
    readonly searchInput;
    readonly userRows;
    readonly userNames;
    readonly memberLimitHelpText;
    readonly newConversationWarning;
    readonly nextButton;
    readonly previousButton;
    readonly messageNote;
    readonly displayedUserNames;
    readonly selectedValues;
    readonly selectedValueRemoveButtons;
    readonly postTextbox;

    constructor(container: Locator) {
        this.container = container;

        this.goButton = container.getByRole('button', {name: 'Go'});
        this.closeButton = container.getByRole('button', {name: 'Close'});
        this.results = container.getByTestId('more-modal-list');
        this.searchInput = container.getByRole('combobox', {name: 'Search for people'});
        this.userNames = moreModalNames(container);
        this.userRows = this.results.getByTestId('direct-message-row');
        this.memberLimitHelpText = container.locator('#multiSelectHelpMemberInfo');
        this.newConversationWarning = container.getByText(
            "This will start a new conversation. If you're adding a lot of people, consider creating a private channel instead.",
        );
        this.nextButton = container.getByText('Next', {exact: true});
        this.previousButton = container.getByText('Previous', {exact: true});
        this.messageNote = container.locator('#multiSelectMessageNote');
        this.displayedUserNames = this.results.locator('[id*="displayedUserName"]');
        this.selectedValues = container.locator('.react-select__multi-value');
        this.postTextbox = container.getByTestId('post_textbox');
        this.selectedValueRemoveButtons = container.locator('.react-select__multi-value__remove');
    }

    /** The result row of the user with the given username. */
    userRow(username: string): Locator {
        return this.userRows.filter({hasText: username});
    }

    /** Text shown anywhere in the modal (e.g. a user's email in a result row). */
    text(text: string, exact?: boolean): Locator {
        return this.container.getByText(text, {exact});
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async selectUser(user: UserProfile) {
        await this.fillSearchInput(user.username);

        // The username must end at the handle: "@sysadmin" must not match the row of "@sysadmina4a39cf".
        // This may fail if there's too many group channels containing the provided user
        const row = this.userRows.getByText(new RegExp(`@${escapeRegExp(user.username)}(?![\\w.-])`));

        await row.click();

        await expect(this.getRemoveButton(user.username)).toBeVisible();
    }

    /**
     * Locates the "Remove {username}" button for a selected user.
     * @param username
     */
    getRemoveButton(username: string): Locator {
        return this.container.getByRole('button', {name: `Remove ${username}`});
    }

    async removeUser(username: string) {
        await this.getRemoveButton(username).click();
    }

    async toHaveNUsersSelected(count: number) {
        await expect(this.container.getByRole('button', {name: /^Remove /})).toHaveCount(count);
    }

    async goToChannel() {
        await this.goButton.click();

        await expect(this.container).not.toBeAttached();
    }

    async toHaveNResults(count: number) {
        await expect(
            this.results.locator('[data-testid="direct-message-row"], [data-testid="group-message-row"]'),
        ).toHaveCount(count);
    }

    /**
     * Types into the search input and waits for the modal's server-side user search for that term.
     * The modal first lists locally matching users, then swaps every row for a loading screen while
     * that search runs, so a row clicked before it answers can be unmounted mid-click.
     */
    async fillSearchInput(text: string) {
        const searchResponse = text
            ? this.container
                  .page()
                  .waitForResponse(
                      (response) =>
                          response.url().endsWith('/api/v4/users/search') &&
                          response.request().postDataJSON()?.term === text,
                  )
            : undefined;

        await this.searchInput.fill(text);
        await searchResponse;
    }

    getUserResult(username: string) {
        return this.results.getByText(`@${username}`, {exact: false});
    }

    async openSelfDirectMessage(username: string) {
        await this.fillSearchInput(username);
        await expect(this.getUserResult(username)).toBeVisible();
        await this.getUserResult(username).click();
        await expect(this.container).not.toBeAttached();
    }

    async toHaveUserAsNthResult(user: UserProfile, index: number) {
        const row = this.results
            .locator('[data-testid="direct-message-row"], [data-testid="group-message-row"]')
            .nth(index);

        await expect(row).toContainText(`@${user.username}`);
    }
}
