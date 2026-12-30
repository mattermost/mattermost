// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

export default class SelectTeamPage {
    readonly page: Page;
    readonly title: Locator;
    readonly content: Locator;
    readonly tagline: Locator;
    readonly loadingScreen: Locator;
    readonly createNewTeamLink: Locator;
    readonly logoutLink: Locator;
    readonly joinNotPermittedError: Locator;
    readonly guestNoChannelsMessage: Locator;

    constructor(page: Page) {
        this.page = page;
        this.title = page.getByText('Teams you can join:');
        this.content = page.locator('#teamsYouCanJoinContent');
        this.tagline = page.getByText('All team communication in one place, searchable and accessible anywhere');
        this.loadingScreen = page.locator('.loading-screen');
        this.createNewTeamLink = page.locator('#createNewTeamLink');
        this.logoutLink = page.locator('#logout');
        this.guestNoChannelsMessage = page.locator('.signup__content');
        this.joinNotPermittedError = page.getByText(
            'The user cannot be added as the domain associated with the account is not permitted.',
        );
    }

    async goto() {
        await this.page.goto('/select_team');
    }

    /**
     * Waits until the browser is on one of the pages of the team with the given name (URL slug).
     */
    async expectOnTeam(teamName: string) {
        await expect.poll(() => this.page.url()).toContain(`/${teamName}/`);
    }

    /** The link to join a team in the list. */
    teamLink(teamDisplayName: string, exact?: boolean): Locator {
        return this.page.getByRole('link', {name: teamDisplayName, exact});
    }

    async toBeVisible() {
        await expect(this.title).toBeVisible();
    }
}
