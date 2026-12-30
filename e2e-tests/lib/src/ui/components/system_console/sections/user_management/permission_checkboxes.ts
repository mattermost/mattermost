// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * Test ids of the permission checkboxes of the channel configuration page (channel moderation)
 * and of the permission scheme pages.
 */
export const permissionCheckboxIds = {
    ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS:
        'all_users-public_channel-manage_public_channel_members_and_read_groups-checkbox',
    ALL_USERS_MANAGE_PRIVATE_CHANNEL_MEMBERS:
        'all_users-private_channel-manage_private_channel_members_and_read_groups-checkbox',
    CREATE_POSTS_GUESTS: 'create_post-guests',
    CREATE_POSTS_MEMBERS: 'create_post-members',
    POST_REACTIONS_GUESTS: 'create_reactions-guests',
    POST_REACTIONS_MEMBERS: 'create_reactions-members',
    MANAGE_MEMBERS_GUESTS: 'manage_members-guests',
    MANAGE_MEMBERS_MEMBERS: 'manage_members-members',
    CHANNEL_MENTIONS_MEMBERS: 'use_channel_mentions-members',
    CHANNEL_MENTIONS_GUESTS: 'use_channel_mentions-guests',
};

/** The channel moderation checkboxes that are native inputs and can be toggled all at once. */
export const moderatedPermissionCheckboxIds = [
    permissionCheckboxIds.CREATE_POSTS_GUESTS,
    permissionCheckboxIds.CREATE_POSTS_MEMBERS,
    permissionCheckboxIds.POST_REACTIONS_GUESTS,
    permissionCheckboxIds.POST_REACTIONS_MEMBERS,
    permissionCheckboxIds.MANAGE_MEMBERS_MEMBERS,
    permissionCheckboxIds.CHANNEL_MENTIONS_GUESTS,
    permissionCheckboxIds.CHANNEL_MENTIONS_MEMBERS,
];

/**
 * Permission checkboxes found by test id inside a container. They are native moderation checkboxes
 * (channel configuration page) or scheme permission widgets (permission scheme pages).
 */
export default class PermissionCheckboxes {
    readonly container: Locator;

    constructor(container: Locator) {
        this.container = container;
    }

    /** The checkbox of a permission, found by its test id. */
    permission(testId: string): Locator {
        return this.container.getByTestId(testId);
    }

    private async isChecked(testId: string) {
        return this.permission(testId).evaluate((el) => {
            if (el instanceof HTMLInputElement) {
                return el.checked || el.indeterminate;
            }
            return el.classList.contains('checked') || el.classList.contains('intermediate');
        });
    }

    private async isNativeCheckbox(testId: string) {
        return this.permission(testId).evaluate((el) => el instanceof HTMLInputElement);
    }

    /** Unchecks a permission; works for the native moderation checkboxes and the scheme permission widgets. */
    async disablePermission(testId: string) {
        const target = this.permission(testId);
        await target.scrollIntoViewIfNeeded();
        if (await this.isChecked(testId)) {
            await target.click({force: true});
        }
        if (await this.isNativeCheckbox(testId)) {
            await expect(target).not.toBeChecked();
        } else {
            await expect(target).not.toHaveClass(/checked/);
        }
    }

    /** Checks a permission; works for the native moderation checkboxes and the scheme permission widgets. */
    async enablePermission(testId: string) {
        const target = this.permission(testId);
        await target.scrollIntoViewIfNeeded();
        if (!(await this.isChecked(testId))) {
            await target.click({force: true});
        }
        if (await this.isNativeCheckbox(testId)) {
            await expect(target).toBeChecked();
        } else {
            await expect(target).toHaveClass(/checked/);
        }
    }

    async enableAllModeratedPermissions() {
        for (const id of moderatedPermissionCheckboxIds) {
            const target = this.permission(id);
            if (!(await target.isChecked())) {
                await target.click({force: true});
            }
        }
    }

    async disableAllModeratedPermissions() {
        for (const id of moderatedPermissionCheckboxIds) {
            const target = this.permission(id);
            if (await target.isChecked()) {
                await target.click({force: true});
            }
        }
    }

    /** Verifies the scheme permission widget is checked or not, from its `checked` class. */
    async expectPermission(testId: string, checked: boolean) {
        const target = this.permission(testId);
        if (checked) {
            await expect(target).toHaveClass(/(^|\s)checked(\s|$)/);
        } else {
            await expect(target).not.toHaveClass(/(^|\s)checked(\s|$)/);
        }
    }

    /** Clicks the scheme permission widget only when it is not already in the wanted state, then verifies it. */
    async setPermission(testId: string, checked: boolean) {
        const target = this.permission(testId);
        await expect(target).toBeVisible();
        const isChecked = /(^|\s)checked(\s|$)/.test((await target.getAttribute('class')) ?? '');
        if (isChecked !== checked) {
            await target.click();
        }
        await this.expectPermission(testId, checked);
    }
}
