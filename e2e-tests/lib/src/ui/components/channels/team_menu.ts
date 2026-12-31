// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

export default class TeamMenu {
    readonly container: Locator;

    readonly invitePeople: Locator;
    readonly teamSettings: Locator;
    readonly manageMembers: Locator;
    readonly viewMembers: Locator;
    readonly viewOrManageMembers: Locator;
    readonly membersItem: Locator;
    readonly leaveTeam: Locator;
    readonly joinAnotherTeam: Locator;
    readonly createTeam: Locator;
    readonly learnAboutTeams: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.invitePeople = container.getByRole('menuitem', {name: 'Invite people Add or invite people to the team'});
        this.teamSettings = container.getByRole('menuitem', {name: 'Team settings'});
        this.manageMembers = container.getByRole('menuitem', {name: 'Manage members'});
        this.viewMembers = container.getByRole('menuitem', {name: /View members/});
        this.viewOrManageMembers = container.getByRole('menuitem', {name: /(View|Manage) members/});
        this.membersItem = container.getByRole('menuitem', {name: /^(View|Manage) members$/});
        this.leaveTeam = container.getByRole('menuitem', {name: 'Leave team'});
        this.joinAnotherTeam = container.getByRole('menuitem', {name: 'Join another team'});
        this.createTeam = container.getByRole('menuitem', {name: 'Create a team'});
        this.learnAboutTeams = container.getByRole('menuitem', {name: 'Learn about teams'});
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async getContainerId() {
        return this.container.getAttribute('id');
    }

    /** A menu item by its name. */
    getMenuItem(name: string | RegExp) {
        return this.container.getByRole('menuitem', {name});
    }

    /** Closes the open menu with Escape. */
    async close() {
        await this.container.page().keyboard.press('Escape');
    }

    async clickInvitePeople() {
        await this.invitePeople.click();
    }

    async clickTeamSettings() {
        await this.teamSettings.click();
    }

    async clickManageMembers() {
        await this.manageMembers.click();
    }

    async clickLeaveTeam() {
        await this.leaveTeam.click();
    }

    async clickCreateTeam() {
        await this.createTeam.click();
    }

    async clickLearnAboutTeams() {
        await this.learnAboutTeams.click();
    }
}
