// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import MultiSelectDialog from './multi_select_dialog';

import {saveSettingButton} from '@/ui/components/system_console/base_components';
import Switch from '@/ui/components/switch';

export type SyncableKind = 'team' | 'channel';

/**
 * System Console -> User Management -> Teams / Channels -> Team Configuration / Channel Configuration.
 * Both pages share the group sync, privacy and group list sections.
 */
export default class TeamChannelConfiguration {
    readonly container: Locator;

    readonly channelProfile: Locator;
    readonly channelManage: Locator;

    readonly syncGroupSwitch: Switch;
    readonly syncGroupLabel: Locator;
    readonly allowAllToggle: Locator;
    readonly allowAllToggleLabel: Locator;
    readonly publicButton: Locator;
    readonly privateButton: Locator;
    readonly manageSyncGroupSwitch: Locator;
    readonly manageAllowAllToggleLabel: Locator;
    readonly managePublicButton: Locator;
    readonly managePrivateButton: Locator;

    /** The "Anyone Can Join" switch of the Team Configuration page. */
    readonly allowAllToggleSwitch: Locator;

    readonly addGroupsToTeamToggle: Locator;
    readonly addGroupsToChannelToggle: Locator;
    readonly addGroupsDialog: MultiSelectDialog;

    readonly groupRows: Locator;
    readonly groupNames: Locator;
    readonly groupsListBody: Locator;
    readonly roleMenu: Locator;
    readonly cancelButton: Locator;

    constructor(container: Locator) {
        this.container = container;
        const page = container.page();

        this.channelProfile = container.locator('#channel_profile');
        this.channelManage = container.locator('#channel_manage');

        this.syncGroupSwitch = new Switch(container, 'syncGroupSwitch-button');
        this.syncGroupLabel = this.channelManage.getByTestId('syncGroupSwitch').getByText('Sync Group Members');
        this.allowAllToggle = container.getByTestId('allow-all-toggle');
        this.allowAllToggleLabel = this.allowAllToggle.getByText('Public channel or private channel');
        this.publicButton = container.getByTestId('allow-all-toggle-public');
        this.privateButton = container.getByTestId('allow-all-toggle-private');

        // The same controls, scoped to the "Manage" section of the page
        this.manageSyncGroupSwitch = this.channelManage.getByTestId('syncGroupSwitch-button');
        this.manageAllowAllToggleLabel = this.channelManage
            .getByTestId('allow-all-toggle')
            .getByText('Public channel or private channel');
        this.managePublicButton = this.channelManage.getByTestId('allow-all-toggle-public');
        this.managePrivateButton = this.channelManage.getByTestId('allow-all-toggle-private');

        this.allowAllToggleSwitch = container.getByTestId('allowAllToggleSwitch');

        this.addGroupsToTeamToggle = container.locator('#addGroupsToTeamToggle');
        this.addGroupsToChannelToggle = container.locator('#addGroupsToChannelToggle');
        this.addGroupsDialog = new MultiSelectDialog(page);

        this.groupRows = container.locator('.group-row');
        this.groupNames = this.groupRows.locator('.group-name');
        this.groupsListBody = container.locator('#groups-list--body');
        // The menu may render outside the page content, so it is found from the page
        this.roleMenu = page.locator('#role-to-be-menu');
        this.cancelButton = container.locator('#cancelButtonSettings');
    }

    /** The first row of the team or channel members grid. */
    firstMemberRow(kind: SyncableKind): Locator {
        return this.container.locator(`#${kind}Members .UserGrid_nameRow`).first();
    }

    /** The role button of the (only) group of the team or channel. */
    groupRole(kind: SyncableKind): Locator {
        return this.container.locator(`#${kind}_groups`).getByTestId('current-role');
    }

    /** An item of the opened role menu, e.g. "Team Admin". */
    roleMenuItem(role: string): Locator {
        return this.roleMenu.getByText(role);
    }

    /** The row of a linked group. */
    groupRow(groupName: string): Locator {
        return this.groupRows.filter({hasText: groupName});
    }

    groupName(groupName: string): Locator {
        return this.groupRow(groupName).locator('.group-name');
    }

    removeGroupLink(groupName: string): Locator {
        return this.groupRow(groupName).locator('.group-actions > a').filter({hasText: 'Remove'});
    }

    /** Opens the "Add Groups" dialog of the team or channel, selects the group with the given name and confirms. */
    async addGroup(kind: SyncableKind, groupName: string) {
        const toggle = kind === 'team' ? this.addGroupsToTeamToggle : this.addGroupsToChannelToggle;
        await toggle.click();
        await this.addGroupsDialog.addGroup(groupName);
    }

    /** Toggles Sync Group Members. The input is hidden behind its track, so the click is forced. */
    async toggleSyncGroupMembers() {
        await this.syncGroupSwitch.input.click({force: true});
    }

    /** Presses the Public or Private button once. */
    async pressPrivacyButton(privacy: 'public' | 'private') {
        await (privacy === 'public' ? this.publicButton : this.privateButton).click({force: true});
    }

    /**
     * Presses the Public or Private button until the page keeps the change.
     * The page loads the channel and its groups after it renders and resets the form when that finishes, which undoes a
     * press made too early, so the press is repeated until the button stays pressed and Save is enabled.
     */
    async pressChannelPrivacyToggle(privacy: 'public' | 'private') {
        const toggle = privacy === 'public' ? this.publicButton : this.privateButton;
        const saveButton = saveSettingButton(this.container.page());
        await expect(async () => {
            if ((await toggle.getAttribute('aria-pressed')) !== 'true') {
                await toggle.click({force: true});
            }
            await expect(toggle).toHaveAttribute('aria-pressed', 'true', {timeout: 2000});
            await expect(saveButton).toBeEnabled({timeout: 2000});
        }).toPass();
    }
}
