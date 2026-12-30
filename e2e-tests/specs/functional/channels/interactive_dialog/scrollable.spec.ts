// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';
import {getUserAndChannelDialog} from './dialog_payloads';

/**
 * @objective Verify the user and channel selects open lists that can be navigated by keyboard and selected.
 */
test(
    'MM-T2498 - Individual User and Channel screens are scrollable',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {user, team, adminClient, command} = await setupDialogCommand(pw, request, {
            trigger: 'user_and_channel_dialog',
            requestPath: '/user_and_channel_dialog_request',
            description: 'Test for user and channel dialog',
            displayName: 'Dialog with user and channel',
        });
        const dialog = getUserAndChannelDialog(command.id, '').dialog;

        // # Create enough channels for the channel list to overflow
        for (let i = 0; i < 20; i++) {
            await adminClient.createChannel(
                pw.random.channel({
                    teamId: team.id,
                    name: `channel-${i}`,
                    displayName: `Channel ${i}`,
                    type: 'O',
                    unique: true,
                }),
            );
        }

        const {channelsPage} = await loginAndOpenTeam(pw, user, team.name);

        // # Post a slash command
        await postSlashCommand(channelsPage, `/${command.trigger} `);
        const modal = channelsPage.appsModal;
        await expect(modal.container).toBeVisible();

        // * Verify the header
        await expect(modal.icon).toHaveAttribute('src', /.+/);
        await expect(modal.title).toHaveText(dialog.title);
        await expect(modal.closeButton).toBeVisible();

        // * Verify the body contains both elements
        await expect(modal.formGroups).toHaveCount(2);

        for (let index = 0; index < 2; index++) {
            const element = dialog.elements[index];
            const group = modal.fieldAt(index);

            await expect(group.label).toContainText(element.display_name);

            // * Verify the dropdown opens on click
            await group.selectInput.scrollIntoViewIfNeeded();
            await expect(group.selectInput).toBeVisible();
            await group.selectInput.click();
            await expect(modal.selectMenu).toBeVisible();
            await expect(modal.selectOptions.first()).toBeVisible();

            // # Navigate through the options with the keyboard
            const input = group.selectSearchInput;
            await input.press('ArrowUp');
            for (let i = 0; i < 10; i++) {
                await input.press('ArrowDown');
            }

            // * The keyboard moved focus to an option of the list
            await expect(modal.focusedSelectOption).toHaveCount(1);
            for (let i = 0; i < 10; i++) {
                await input.press('ArrowUp');
            }
            await expect(modal.focusedSelectOption).toHaveCount(1);

            // # Select one element to close the dropdown
            await modal.selectOptions.first().click({force: true});

            // * The menu closed and the selection is shown
            await expect(modal.selectMenu).toHaveCount(0);
            await expect(modal.singleValues).toHaveCount(index + 1);

            if (element.help_text) {
                await expect(group.helpText).toContainText(element.help_text);
            }
        }

        // * Verify the footer buttons
        await expect(modal.cancelButton).toHaveText('Cancel');
        await expect(modal.submitButton).toHaveText(dialog.submit_label);

        await modal.close();
    },
);
