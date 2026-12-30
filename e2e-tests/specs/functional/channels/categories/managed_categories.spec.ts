// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {setupManagedCategoriesTest} from './helpers';

async function enableManagedCategories(adminClient: any) {
    await adminClient.patchConfig({
        TeamSettings: {
            EnableManagedChannelCategories: true,
        },
    });
}

async function createChannelWithManagedCategory(
    adminClient: any,
    teamId: string,
    categoryName: string,
    channelSuffix: string,
) {
    const channel = await adminClient.createChannel({
        team_id: teamId,
        name: `managed-cat-${channelSuffix}-${Date.now()}`,
        display_name: `Managed ${channelSuffix} ${Date.now()}`,
        type: 'O',
    });
    await adminClient.patchChannel(channel.id, {managed_category_name: categoryName});
    return channel;
}

test.describe('Managed Channel Categories', () => {
    /**
     * @objective Verify that a managed category is only visible to users who are members of at least one channel in it.
     */
    test(
        'managed category is only visible when user is a member of a channel in it',
        {tag: '@managed_categories'},
        async ({pw}) => {
            await pw.ensureFeatureFlag('ManagedChannelCategories', true);
            // # Initialize setup and create a channel with a managed category (without adding the user)
            const {adminUser, adminClient, team, user} = await setupManagedCategoriesTest(pw);
            await pw.skipIfNoLicense();
            await enableManagedCategories(adminClient);
            await adminClient.addToTeam(team.id, adminUser.id);

            await createChannelWithManagedCategory(adminClient, team.id, 'Secret Ops', 'secret');

            // # Log in as regular user who is not a member of the channel
            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            // * Verify the managed category is not visible
            const sidebar = channelsPage.sidebarLeft.container;
            await expect(sidebar.getByText('Secret Ops')).not.toBeVisible();
        },
    );
});
