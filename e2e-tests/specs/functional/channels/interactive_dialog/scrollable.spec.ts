// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {appsModal, closeAppsModal, loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';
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

        const {channelsPage, page} = await loginAndOpenTeam(pw, user, team.name);

        // # Post a slash command
        await postSlashCommand(channelsPage, `/${command.trigger} `);
        const modal = appsModal(page);
        await expect(modal).toBeVisible();

        // * Verify the header
        await expect(modal.locator('#appsModalIconUrl')).toHaveAttribute('src', /.+/);
        await expect(modal.locator('#appsModalLabel')).toHaveText(dialog.title);
        await expect(modal.getByRole('button', {name: 'Close'}).first()).toBeVisible();

        // * Verify the body contains both elements
        const groups = modal.locator('.modal-body').locator('> .form-group');
        await expect(groups).toHaveCount(2);

        for (let index = 0; index < 2; index++) {
            const element = dialog.elements[index];
            const group = groups.nth(index);

            await expect(group.locator('label').first()).toContainText(element.display_name);

            // * Verify the dropdown opens on click
            const select = group.locator('[id^="MultiInput_"]');
            await select.scrollIntoViewIfNeeded();
            await expect(select).toBeVisible();
            await select.click();
            await expect(page.locator('.react-select__menu')).toBeVisible();
            await expect(page.locator('.react-select__option').first()).toBeVisible();

            // # Navigate through the options with the keyboard
            const input = select.locator('input');
            await input.press('ArrowUp');
            for (let i = 0; i < 10; i++) {
                await input.press('ArrowDown');
            }
            await expect(page.locator('.react-select__option').first()).toBeAttached();
            for (let i = 0; i < 10; i++) {
                await input.press('ArrowUp');
            }
            await expect(page.locator('.react-select__option').first()).toBeAttached();

            // # Select one element to close the dropdown
            await page.locator('.react-select__option').first().click({force: true});

            if (element.help_text) {
                await expect(group.locator('.help-text')).toContainText(element.help_text);
            }
        }

        // * Verify the footer buttons
        await expect(modal.locator('#appsModalCancel')).toHaveText('Cancel');
        await expect(modal.locator('#appsModalSubmit')).toHaveText(dialog.submit_label);

        await closeAppsModal(page);
    },
);
