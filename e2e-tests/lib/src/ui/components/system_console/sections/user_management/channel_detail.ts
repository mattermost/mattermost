// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import ChannelsList from './channels_list';
import MembersBlock from './members_block';
import PermissionCheckboxes from './permission_checkboxes';

import {saveSettingButton} from '@/ui/components/system_console/base_components';
import Switch from '@/ui/components/switch';
import ConfirmModal from '@/ui/components/confirm_modal';

/**
 * System Console -> User Management -> Channels -> Channel Configuration
 * Accessed by clicking Edit on a channel row in the Channels list
 */
export default class ChannelDetail {
    readonly container: Locator;

    readonly policyEnforceSwitch: Switch;
    readonly membersBlock: MembersBlock;
    readonly channelsList: ChannelsList;

    // Channel moderation (the permission checkboxes of the page)
    readonly moderation: PermissionCheckboxes;
    readonly disabledMemberNote: Locator;

    readonly saveButton: Locator;
    readonly unarchiveButton: Locator;
    readonly archiveButton: Locator;
    readonly adminPanels: Locator;
    readonly teamName: Locator;
    readonly confirmModal: ConfirmModal;

    constructor(container: Locator) {
        this.container = container;

        this.policyEnforceSwitch = new Switch(container, 'policy-enforce-toggle-button');
        this.membersBlock = new MembersBlock(container, 'channel');
        this.channelsList = new ChannelsList(container);

        this.moderation = new PermissionCheckboxes(container);
        this.disabledMemberNote = this.moderationNote('manageMembers-disabledMember');

        this.saveButton = saveSettingButton(container);
        this.unarchiveButton = container.getByRole('button', {name: 'Unarchive Channel'});
        this.archiveButton = container.getByRole('button', {name: 'Archive Channel'});
        this.adminPanels = container.locator('.AdminPanel');
        this.teamName = container.locator('#channel_profile .channel-team');
        this.confirmModal = ConfirmModal.onPage(container.page());
    }

    /** Opens the channel configuration page. */
    async goto(channelId: string) {
        await this.container.page().goto(`/admin_console/user_management/channels/${channelId}`);
    }

    /** Opens the channel configuration page from the channels list. */
    async visit(channelName: string) {
        await this.channelsList.goto();
        await this.channelsList.openChannelConfig(channelName);
    }

    /** The message that explains why Post Reactions is disabled by a higher scoped scheme. */
    postReactionsNote(kind: 'disabledGuest' | 'disabledBoth'): Locator {
        return this.moderationNote(`postReactions-${kind}`);
    }

    /** The message that explains why Channel Mentions is disabled because Create Posts is off. */
    channelMentionsNote(
        kind: 'disabledGuestsDueToCreatePosts' | 'disabledMemberDueToCreatePosts' | 'disabledBothDueToCreatePosts',
    ): Locator {
        return this.moderationNote(`channelMentions-${kind}`);
    }

    /** The message that explains why a channel moderation option is disabled or unavailable. */
    private moderationNote(name: string): Locator {
        return this.container.getByTestId(`admin-channel_settings-channel_moderation-${name}`);
    }

    /**
     * Saves the channel configuration and waits for the redirect to the channel list.
     * When `channelName` is given, reopens that channel's configuration afterwards.
     */
    async saveConfigForChannel(channelName: string | null = null, confirm = false) {
        if (!(await this.saveButton.isEnabled())) {
            return;
        }
        await this.saveButton.click();
        if (confirm) {
            await this.confirmModal.confirmButton.click();
        }
        await expect(this.container.page()).toHaveURL(/\/admin_console\/user_management\/channels$/);
        await expect(this.channelsList.searchInput).toBeVisible();

        if (channelName) {
            await this.channelsList.openChannelConfig(channelName);
        }
    }

    async enablePolicyEnforcement() {
        await expect(this.policyEnforceSwitch.input).toBeVisible();
        if (!(await this.policyEnforceSwitch.isChecked())) {
            await this.policyEnforceSwitch.check();
        }
    }
}
