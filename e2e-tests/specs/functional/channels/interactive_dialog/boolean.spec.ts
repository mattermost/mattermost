// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {appsModal, closeAppsModal, loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';
import {getBooleanDialog} from './dialog_payloads';

/**
 * @objective Verify the interactive dialog renders a boolean element as a checked checkbox with label and help text
 */
test('MM-T2502 - Boolean element check', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    // # Create a command that opens a dialog with a boolean element
    const {user, team, command} = await setupDialogCommand(pw, request, {
        trigger: 'boolean_dialog',
        requestPath: '/boolean_dialog_request',
        description: 'Test for boolean dialog',
        displayName: 'Simple Dialog with boolean element',
    });
    const dialog = getBooleanDialog(command.id, '').dialog;
    const {channelsPage, page} = await loginAndOpenTeam(pw, user, team.name);

    // # Post the slash command
    await postSlashCommand(channelsPage, `/${command.trigger} `);

    // * The apps form modal opens
    const modal = appsModal(page);
    await expect(modal).toBeVisible();

    // * The header contains the icon, title and close button
    const header = modal.locator('.modal-header');
    await expect(header.locator('#appsModalIconUrl')).toHaveAttribute('src', /.+/);
    await expect(header.locator('#appsModalLabel')).toHaveText(dialog.title);
    await expect(header.getByRole('button', {name: 'Close'}).first()).toBeVisible();

    // * The body contains the boolean element
    const groups = modal.locator('.modal-body > .form-group');
    await expect(groups).toHaveCount(1);
    const element = dialog.elements[0];
    expect(element.name).toBe('boolean_input');

    const group = groups.first();
    await expect(group.locator('label').first()).toContainText(element.display_name);
    const checkbox = group.locator('.checkbox');
    await expect(checkbox).toBeVisible();
    await expect(checkbox.getByRole('checkbox')).toBeChecked();
    await expect(checkbox.locator('span')).toHaveText(element.placeholder);
    await expect(group.locator('.help-text')).toContainText(element.help_text);

    // * The footer contains cancel and submit buttons
    await expect(modal.locator('#appsModalCancel')).toHaveText('Cancel');
    await expect(modal.locator('#appsModalSubmit')).toHaveText(dialog.submit_label);

    await closeAppsModal(page);
});
