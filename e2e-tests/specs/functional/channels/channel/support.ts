// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';

import {expect, type ChannelsPage} from '@mattermost/playwright-lib';

/**
 * Opens the Browse Channels type filter and chooses one of its options.
 */
export async function chooseChannelTypeFilter(channelsPage: ChannelsPage, optionName: string) {
    const modal = channelsPage.browseChannelsModal;
    await modal.container.getByRole('button', {name: 'Channel type filter'}).click();
    await channelsPage.page.getByRole('menuitemradio', {name: optionName}).click();
}

export async function expectChannelTypeFilter(channelsPage: ChannelsPage, label: string) {
    await expect(channelsPage.browseChannelsModal.container.locator('#menuWrapper')).toContainText(label);
}

/**
 * Removes permissions from a built-in role and returns a restore function.
 * The suite resets roles before each test; restore keeps a single test from
 * leaking a patch into later steps of the same test.
 */
export async function withoutRolePermissions(adminClient: Client4, roleName: string, remove: string[]) {
    const role = await adminClient.getRoleByName(roleName);
    const original = role.permissions;
    const next = original.filter((permission) => !remove.includes(permission));
    if (next.length !== original.length) {
        await adminClient.patchRole(role.id, {permissions: next});
    }

    return async () => {
        await adminClient.patchRole(role.id, {permissions: original});
    };
}

/**
 * Adds permissions to a built-in role and returns a restore function.
 */
export async function withRolePermissions(adminClient: Client4, roleName: string, add: string[]) {
    const role = await adminClient.getRoleByName(roleName);
    const original = role.permissions;
    const missing = add.filter((permission) => !original.includes(permission));
    if (missing.length) {
        await adminClient.patchRole(role.id, {permissions: [...original, ...missing]});
    }

    return async () => {
        await adminClient.patchRole(role.id, {permissions: original});
    };
}

/**
 * Opens the channel settings modal on its Info tab.
 */
export async function openInfo(channelsPage: ChannelsPage) {
    const settings = await channelsPage.openChannelSettings();
    const info = await settings.openInfoTab();
    return {settings, info};
}
