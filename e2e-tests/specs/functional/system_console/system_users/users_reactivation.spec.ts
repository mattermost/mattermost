// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a reactivated user returns to their normal spot in the Direct Messages modal list, without the
 * Deactivated label
 *
 * @precondition
 * Not applicable to Cloud
 */
test(
    'MM-T952 Reactivating a user results in them showing up in the normal spot in the list, without the `Deactivated` label',
    {tag: '@system_console'},
    async ({pw}) => {
        const {adminClient, adminUser, team} = await pw.initSetup();

        // # Create two users with the same random prefix
        const id = pw.random.id();
        const user1 = await pw.createNewUserProfile(adminClient, {prefix: `${id}_a_`});
        const user2 = await pw.createNewUserProfile(adminClient, {prefix: `${id}_b_`});

        // # Send a DM to both users so they show up in the DM modal
        for (const user of [user1, user2]) {
            const dm = await adminClient.createDirectChannel([adminUser.id, user.id]);
            await adminClient.createPost({channel_id: dm.id, message: 'Hello, this is a small message'});
        }

        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open the Direct Messages modal and search for the shared prefix
        const dmModal = await channelsPage.openDirectChannelsModal();
        await dmModal.fillSearchInput(id);

        const rows = dmModal.results.getByTestId('direct-message-row');
        const row1 = rows.filter({hasText: user1.username});
        const row2 = rows.filter({hasText: user2.username});

        // * Verify both users are listed without the deactivated label, and note their order
        await expect(rows).toHaveCount(2);
        await expect(row1).not.toContainText('Deactivated');
        await expect(row2).not.toContainText('Deactivated');
        const user1First = (await rows.nth(0).innerText()).includes(user1.username);
        const [firstUser, secondUser] = user1First ? [user1, user2] : [user2, user1];

        // # Deactivate user 1
        await adminClient.updateUserActive(user1.id, false);

        // * Verify user 1 is shown last with the deactivated label, and user 2 before it
        await expect(rows.nth(0)).toContainText(user2.username);
        await expect(rows.nth(1)).toContainText(user1.username);
        await expect(row1).toContainText('Deactivated');

        // # Reactivate user 1
        await adminClient.updateUserActive(user1.id, true);

        // * Verify user 1 is back in its original spot without the deactivated label
        await expect(row1).not.toContainText('Deactivated');
        await expect(rows.nth(0)).toContainText(firstUser.username);
        await expect(rows.nth(1)).toContainText(secondUser.username);
        await expect(row2).not.toContainText('Deactivated');
    },
);
