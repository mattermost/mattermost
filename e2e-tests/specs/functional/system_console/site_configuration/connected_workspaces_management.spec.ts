// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, hasSharedChannelsLicense} from '@mattermost/playwright-lib';
import type {PlaywrightExtended, SystemConsolePage} from '@mattermost/playwright-lib';

async function setupConnectedWorkspaces(pw: PlaywrightExtended) {
    // The shared channels service only starts at boot, so a config change at runtime would not turn it on
    await pw.ensureServerEnv('MM_CONNECTEDWORKSPACESSETTINGS_ENABLESHAREDCHANNELS', 'true');

    const {adminUser, adminClient, team} = await pw.initSetup();

    const license = await adminClient.getClientLicenseOld();
    test.skip(!hasSharedChannelsLicense(license), 'Skipping test - server does not have Shared Channels license');

    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'shared-channel', displayName: 'Shared Channel', unique: true}),
    );
    const team2 = await adminClient.createTeam(await pw.random.team('testing-team-2', 'Testing Team 2'));
    const {page, context, systemConsolePage} = await pw.testBrowser.login(adminUser);
    await context.grantPermissions(['clipboard-read', 'clipboard-write']);

    return {
        page,
        systemConsolePage,
        connectedWorkspaces: systemConsolePage.connectedWorkspaces,
        team,
        team2,
        channel,
        adminClient,
    };
}

async function verifyInviteDialog(connectedWorkspaces: SystemConsolePage['connectedWorkspaces'], name: string) {
    const dialog = connectedWorkspaces.inviteDialog(name);

    // * Verify heading and instructions
    await expect(dialog.heading).toBeVisible();
    await expect(dialog.instructions).toBeVisible();
    await expect(dialog.securityNote).toBeVisible();
    await expect(dialog.shareNote).toBeVisible();

    for (const groupName of ['Encrypted invitation code', 'Password']) {
        const copyButton = dialog.copyButton(groupName);

        // # Copy the value
        await expect(copyButton).toHaveText('Copy');
        await copyButton.click();

        // * Verify the button text changes and the value was copied to the clipboard
        await expect(copyButton).toHaveText('Copied');
        const value = await dialog.valueTextbox(groupName).inputValue();
        expect(value).toBeTruthy();
        expect(await dialog.readClipboard()).toContain(value);
    }

    // # Close the dialog
    await dialog.doneButton.click();

    // * Verify the dialog closed
    await expect(dialog.container).not.toBeVisible();
}

/**
 * @objective Verify the Connected Workspaces page shows its empty state when no connection exists
 */
test('Connected Workspaces empty state', {tag: '@system_console'}, async ({pw}) => {
    const {systemConsolePage, connectedWorkspaces} = await setupConnectedWorkspaces(pw);

    // # Open the System Console and the Connected Workspaces page
    await systemConsolePage.goto();
    await systemConsolePage.sidebar.siteConfiguration.connectedWorkspaces.click();

    // * Verify the empty state content
    await expect(connectedWorkspaces.listHeading).toBeVisible();
    await expect(connectedWorkspaces.shareChannelsHeading).toBeVisible();
    await expect(connectedWorkspaces.emptyStateText).toBeVisible();
});

/**
 * @objective Verify accepting an invitation with a bad code and password shows an error and can be cancelled
 */
test('Connected Workspaces accept invitation with bad codes', {tag: '@system_console'}, async ({pw}) => {
    const {systemConsolePage, connectedWorkspaces, team2} = await setupConnectedWorkspaces(pw);
    const dialog = connectedWorkspaces.acceptInviteDialog;
    const orgDisplayName = 'Testing Org Name ' + pw.random.id();

    await systemConsolePage.gotoConnectedWorkspaces();

    // # Open the create menu, then the accept dialog
    await connectedWorkspaces.addConnectionButton.click();
    await connectedWorkspaces.acceptInvitationItem.click();

    // * Verify the dialog, its instructions and that Accept is disabled
    await expect(dialog.heading).toBeVisible();
    await expect(dialog.subtitle).toBeVisible();
    await expect(dialog.instructions).toBeVisible();
    await expect(dialog.acceptButton).toBeDisabled();

    // # Enter an organization name, a bad invitation code and a bad password
    await dialog.organizationNameInput.fill(orgDisplayName);
    await dialog.invitationCodeInput.fill('abc123');
    await dialog.passwordInput.fill('123abc');

    // * Verify Accept is still disabled until a team is selected
    await expect(dialog.acceptButton).toBeDisabled();

    // # Select a team and try to accept
    await connectedWorkspaces.selectDestinationTeam(team2.display_name);
    await dialog.acceptButton.click();

    // * Verify the error is shown
    await expect(dialog.errorMessage).toBeVisible();

    // # Cancel
    await dialog.cancelButton.click();

    // * Verify the dialog closed
    await expect(dialog.container).not.toBeVisible();
});

/**
 * @objective Verify a connection can be created, edited, shared channels managed, an invitation regenerated, and the connection deleted
 */
test('Connected Workspaces create new connection lifecycle', {tag: '@system_console'}, async ({pw}) => {
    const {page, systemConsolePage, connectedWorkspaces, team, team2, channel} = await setupConnectedWorkspaces(pw);
    const orgDisplayName = 'Testing Org Name ' + pw.random.id();
    const orgDisplayName2 = 'new display name here ' + pw.random.id();

    await systemConsolePage.gotoConnectedWorkspaces();

    const nameInput = connectedWorkspaces.organizationNameInput;
    const teamInput = connectedWorkspaces.destinationTeamInput;
    const sharedChannels = connectedWorkspaces.sharedChannels;
    const backLink = connectedWorkspaces.backLink;

    await test.step('create', async () => {
        // # Click create
        await connectedWorkspaces.addConnectionButton.click();
        await connectedWorkspaces.createConnectionItem.click();

        // * Verify on the create page with the name focused
        await expect(page).toHaveURL(/\/secure_connections\/create/);
        await expect(nameInput).toBeFocused();

        // # Enter name and select team, then save
        await nameInput.fill(orgDisplayName);
        await connectedWorkspaces.selectDestinationTeam(team.display_name);
        await connectedWorkspaces.saveButton.click();

        // * Verify the page changed
        await expect(page).not.toHaveURL(/\/secure_connections\/create/);
    });

    await test.step('created dialog', async () => {
        // * Verify the connection created dialog
        await verifyInviteDialog(connectedWorkspaces, 'Connection created');
    });

    await test.step('basic details', async () => {
        // * Verify name, team and the pending status
        await expect(nameInput).not.toBeFocused();
        await expect(nameInput).toHaveValue(orgDisplayName);
        await expect(teamInput).toHaveText(team.display_name);
        await expect(connectedWorkspaces.connectionPending).toBeVisible();
    });

    await test.step('shared channels - empty', async () => {
        await expect(sharedChannels.emptyHeading).toBeVisible();
        await expect(sharedChannels.emptyText).toBeVisible();
    });

    await test.step('add channel', async () => {
        // * Verify title and subtitle
        await expect(sharedChannels.title).toBeVisible();
        await expect(sharedChannels.subtitle).toBeVisible();

        // # Open the add channels dialog
        await sharedChannels.addChannelsButton.click();

        await expect(sharedChannels.selectDialogText).toBeVisible();

        // # Search for and pick the channel
        await expect(sharedChannels.channelSearch).toBeFocused();
        await sharedChannels.searchChannel(channel.display_name);
        await expect(sharedChannels.channelOption(channel.display_name)).toBeVisible();
        await sharedChannels.submitSearchSelection();

        // # Share
        await sharedChannels.shareButton.click();

        // * Verify the dialog closed
        await expect(sharedChannels.selectDialog).not.toBeVisible();
    });

    await test.step('shared channels', async () => {
        // * Verify the tabs
        await expect(sharedChannels.tab(orgDisplayName)).toBeVisible();
        await expect(sharedChannels.tab('Your channels', true)).toBeVisible();

        // * Verify the table headers
        await expect(sharedChannels.columnHeader('Name')).toBeVisible();
        await expect(sharedChannels.columnHeader('Current Team')).toBeVisible();

        // * Verify the shared channel row
        await expect(sharedChannels.cell(0, channel.display_name)).toBeVisible();
        await expect(sharedChannels.cell(0, team.display_name)).toBeVisible();
    });

    await test.step('remove channel', async () => {
        // # Prompt to remove the channel
        await sharedChannels.removeRow(0);

        // * Verify the remove prompt
        await expect(sharedChannels.removeDialogHeading).toBeVisible();
        await expect(sharedChannels.removeDialogText).toBeVisible();

        // # Confirm
        await sharedChannels.removeConfirmButton.click();

        // * Verify no channels are shared
        await expect(sharedChannels.emptyHeading).toBeVisible();
    });

    await test.step('change display name and destination team', async () => {
        // * Verify there are no changes to save
        await expect(connectedWorkspaces.saveButton).toBeDisabled();

        // # Change the name and the team, then save
        await nameInput.fill(orgDisplayName2);
        await connectedWorkspaces.selectDestinationTeam(team2.display_name);
        await connectedWorkspaces.saveButton.click();

        // * Verify the saved name and team
        await expect(nameInput).toHaveValue(orgDisplayName2);
        await expect(teamInput).toHaveText(team2.display_name);
        await expect(connectedWorkspaces.saveButton).toBeDisabled();
    });

    await test.step('can go back', async () => {
        // # Go back to the list page
        await backLink.click();

        // * Verify the list page
        await expect(connectedWorkspaces.listHeadingOnPage).toBeVisible();
    });

    const row = connectedWorkspaces.connectionRow(orgDisplayName2);
    const rowMenuButton = connectedWorkspaces.rowMenuButton(orgDisplayName2);

    await test.step('connection row - basics', async () => {
        // # Open the connection detail, then go back
        await row.click();
        await backLink.click();

        // * Verify the connection status
        await expect(connectedWorkspaces.connectionRowPending(orgDisplayName2)).toBeVisible();

        // # Open the menu and click Edit
        await rowMenuButton.click();
        await connectedWorkspaces.rowMenuItem('Edit').click();

        // # Go back to the list page
        await backLink.click();
    });

    await test.step('connection row - generate invitation', async () => {
        // # Open the menu and generate an invitation
        await rowMenuButton.click();
        await connectedWorkspaces.rowMenuItem('Generate invitation code').click();

        await verifyInviteDialog(connectedWorkspaces, 'Invitation code');
    });

    await test.step('connection row - delete connection', async () => {
        // # Open the menu and prompt delete
        await rowMenuButton.click();
        await connectedWorkspaces.rowMenuItem('Delete').click();

        // * Verify the delete dialog, then confirm
        await expect(connectedWorkspaces.deleteDialogHeading).toBeVisible();
        await connectedWorkspaces.deleteConfirmButton.click();

        // * Verify the connection is deleted and the dialog closed
        await expect(row).toHaveCount(0);
        await expect(connectedWorkspaces.deleteDialog).not.toBeVisible();
    });
});
