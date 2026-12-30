// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';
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
    const {channelsPage} = await loginAndOpenTeam(pw, user, team.name);

    // # Post the slash command
    await postSlashCommand(channelsPage, `/${command.trigger} `);

    // * The apps form modal opens
    const modal = channelsPage.appsModal;
    await expect(modal.container).toBeVisible();

    // * The header contains the icon, title and close button
    await expect(modal.icon).toHaveAttribute('src', /.+/);
    await expect(modal.title).toHaveText(dialog.title);
    await expect(modal.closeButton).toBeVisible();

    // * The body contains the boolean element
    await expect(modal.formGroups).toHaveCount(1);
    const element = dialog.elements[0];
    expect(element.name).toBe('boolean_input');

    const field = modal.fieldAt(0);
    await expect(field.label).toContainText(element.display_name);
    await expect(field.checkbox).toBeVisible();
    await expect(field.checkboxInput).toBeChecked();
    await expect(field.checkboxText).toHaveText(element.placeholder);
    await expect(field.helpText).toContainText(element.help_text);

    // * The footer contains cancel and submit buttons
    await expect(modal.cancelButton).toHaveText('Cancel');
    await expect(modal.submitButton).toHaveText(dialog.submit_label);

    await modal.close();
});
