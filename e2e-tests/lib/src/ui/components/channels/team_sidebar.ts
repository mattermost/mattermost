// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The team sidebar, the column of team buttons at the far left of the channels view.
 */
export default class ChannelsTeamSidebar {
    readonly container: Locator;

    constructor(container: Locator) {
        this.container = container;
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    /**
     * Locates the button of a team by the team name (the URL slug).
     */
    teamButton(teamName: string): Locator {
        return this.container.locator(`#${teamName}TeamButton`);
    }

    /**
     * Locates the icon image of a team's button.
     */
    teamIcon(teamName: string): Locator {
        return this.teamButton(teamName).getByTestId('teamIconImage');
    }

    /**
     * Locates the button of a team by the team's display name, anywhere on the page.
     */
    teamButtonByDisplayName(teamDisplayName: string): Locator {
        const escapedName = teamDisplayName.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
        return this.container.page().getByRole('button', {name: new RegExp(`^${escapedName} team`, 'i')});
    }

    /**
     * The mention/unread badge of a team's button, by the team's name.
     */
    teamBadge(teamName: string): Locator {
        return this.teamButton(teamName).locator('.badge');
    }

    /**
     * Switches to another team via its button, found by the team's name.
     */
    async switchToTeam(teamName: string) {
        const teamButton = this.teamButton(teamName);
        await teamButton.waitFor();
        await teamButton.click();
    }

    async switchToTeamByDisplayName(teamDisplayName: string) {
        await this.teamButtonByDisplayName(teamDisplayName).click();
    }

    async toHaveTeamMentionCount(teamDisplayName: string, count: number) {
        await expect(this.teamButtonByDisplayName(teamDisplayName)).toHaveAccessibleName(
            `${teamDisplayName.toLowerCase()} team, ${count} mentions`,
        );
    }

    async toHaveTeamNoUnread(teamDisplayName: string) {
        await expect(this.teamButtonByDisplayName(teamDisplayName)).toHaveAccessibleName(
            `${teamDisplayName.toLowerCase()} team`,
        );
    }

    async toHaveTeamUnread(teamDisplayName: string, teamId: string) {
        const teamButton = this.teamButtonByDisplayName(teamDisplayName);
        await expect(teamButton).toHaveAccessibleName(`${teamDisplayName.toLowerCase()} team unread`);
        await expect(teamButton.getByTestId(`team-badge-${teamId}`)).toBeVisible();
        await expect(teamButton.getByTestId(`team-badge-${teamId}`)).toHaveText('');
    }
}
