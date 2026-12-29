// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test, hasSharedChannelsLicense} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

const CONNECTED_WORKSPACES_URL = '/admin_console/site_config/secure_connections';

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
    const {page, context} = await pw.testBrowser.login(adminUser);
    await context.grantPermissions(['clipboard-read', 'clipboard-write']);

    return {page, team, team2, channel, adminClient};
}

async function selectDestinationTeam(page: Page, displayName: string) {
    const input = page.getByTestId('destination-team-input');
    await input.click();
    await input.getByRole('combobox').pressSequentially(displayName);
    await page.keyboard.press('Enter');
}

async function verifyInviteDialog(page: Page, name: string) {
    const dialog = page.getByRole('dialog', {name});

    // * Verify heading and instructions
    await expect(dialog.getByRole('heading', {name})).toBeVisible();
    await expect(
        dialog.getByText(
            'Please share the invitation code and password with the administrator of the server you want to connect with.',
        ),
    ).toBeVisible();
    await expect(dialog.getByText('Share these two separately to avoid a security compromise')).toBeVisible();
    await expect(dialog.getByText('Share this code and password')).toBeVisible();

    for (const groupName of ['Encrypted invitation code', 'Password']) {
        // The Copy button follows its textbox, and keeps being the same element when its text becomes "Copied"
        const textbox = dialog.getByRole('textbox', {name: groupName});
        const copyButton = textbox.locator('xpath=following::button[1]');

        // # Copy the value
        await expect(copyButton).toHaveText('Copy');
        await copyButton.click();

        // * Verify the button text changes and the value was copied to the clipboard
        await expect(copyButton).toHaveText('Copied');
        const value = await textbox.inputValue();
        expect(value).toBeTruthy();
        expect(await page.evaluate(() => navigator.clipboard.readText())).toContain(value);
    }

    // # Close the dialog
    await dialog.getByRole('button', {name: 'Done'}).click();

    // * Verify the dialog closed
    await expect(dialog).not.toBeVisible();
}

/**
 * @objective Verify the Connected Workspaces page shows its empty state when no connection exists
 */
test('Connected Workspaces empty state', {tag: '@system_console'}, async ({pw}) => {
    const {page} = await setupConnectedWorkspaces(pw);

    // # Open the System Console and the Connected Workspaces page
    await page.goto('/admin_console');
    await page.locator("a[id='site_config/secure_connections']").click();

    // * Verify the empty state content
    const section = page.getByTestId('secureConnectionsSection');
    await expect(section.getByRole('heading', {name: 'Connected Workspaces'})).toBeVisible();
    await expect(section.getByRole('heading', {name: 'Share channels'})).toBeVisible();
    await expect(
        section.getByText('Connecting with an external workspace allows you to share channels with them'),
    ).toBeVisible();
});

/**
 * @objective Verify accepting an invitation with a bad code and password shows an error and can be cancelled
 */
test('Connected Workspaces accept invitation with bad codes', {tag: '@system_console'}, async ({pw}) => {
    const {page, team2} = await setupConnectedWorkspaces(pw);
    const orgDisplayName = 'Testing Org Name ' + pw.random.id();

    await page.goto(CONNECTED_WORKSPACES_URL);

    // # Open the create menu, then the accept dialog
    await page.getByRole('button', {name: 'Add a connection'}).first().click();
    await page.getByRole('menuitem', {name: 'Accept an invitation'}).click();

    const dialog = page.getByRole('dialog', {name: 'Accept a connection invite'});

    // * Verify the dialog, its instructions and that Accept is disabled
    await expect(dialog.getByRole('heading', {name: 'Accept a connection invite'})).toBeVisible();
    await expect(dialog.getByText('Accept a secure connection from another server')).toBeVisible();
    await expect(
        dialog.getByText(
            'Enter the encrypted invitation code shared to you by the admin of the server you are connecting with.',
        ),
    ).toBeVisible();
    await expect(dialog.getByRole('button', {name: 'Accept'})).toBeDisabled();

    // # Enter an organization name, a bad invitation code and a bad password
    await dialog.getByRole('textbox', {name: 'Organization name'}).fill(orgDisplayName);
    await dialog.getByRole('textbox', {name: 'Encrypted invitation code'}).fill('abc123');
    await dialog.getByRole('textbox', {name: 'Password'}).fill('123abc');

    // * Verify Accept is still disabled until a team is selected
    await expect(dialog.getByRole('button', {name: 'Accept'})).toBeDisabled();

    // # Select a team and try to accept
    await selectDestinationTeam(page, team2.display_name);
    await dialog.getByRole('button', {name: 'Accept'}).click();

    // * Verify the error is shown
    await expect(dialog.getByText('There was an error while accepting the invite.')).toBeVisible();

    // # Cancel
    await dialog.getByRole('button', {name: 'Cancel'}).click();

    // * Verify the dialog closed
    await expect(dialog).not.toBeVisible();
});

/**
 * @objective Verify a connection can be created, edited, shared channels managed, an invitation regenerated, and the connection deleted
 */
test('Connected Workspaces create new connection lifecycle', {tag: '@system_console'}, async ({pw}) => {
    const {page, team, team2, channel} = await setupConnectedWorkspaces(pw);
    const orgDisplayName = 'Testing Org Name ' + pw.random.id();
    const orgDisplayName2 = 'new display name here ' + pw.random.id();

    await page.goto(CONNECTED_WORKSPACES_URL);

    const nameInput = page.getByTestId('organization-name-input');
    const teamInput = page.getByTestId('destination-team-input');
    const sharedChannels = page.getByTestId('shared_channels_section');
    const backLink = page.locator('a.back');

    await test.step('create', async () => {
        // # Click create
        await page.getByRole('button', {name: 'Add a connection'}).first().click();
        await page.getByRole('menuitem', {name: 'Create a connection'}).click();

        // * Verify on the create page with the name focused
        await expect(page).toHaveURL(/\/secure_connections\/create/);
        await expect(nameInput).toBeFocused();

        // # Enter name and select team, then save
        await nameInput.fill(orgDisplayName);
        await selectDestinationTeam(page, team.display_name);
        await page.getByRole('button', {name: 'Save'}).click();

        // * Verify the page changed
        await expect(page).not.toHaveURL(/\/secure_connections\/create/);
    });

    await test.step('created dialog', async () => {
        // * Verify the connection created dialog
        await verifyInviteDialog(page, 'Connection created');
    });

    await test.step('basic details', async () => {
        // * Verify name, team and the pending status
        await expect(nameInput).not.toBeFocused();
        await expect(nameInput).toHaveValue(orgDisplayName);
        await expect(teamInput).toHaveText(team.display_name);
        await expect(page.getByText('Connection Pending')).toBeVisible();
    });

    await test.step('shared channels - empty', async () => {
        await expect(sharedChannels.getByRole('heading', {name: "You haven't shared any channels"})).toBeVisible();
        await expect(sharedChannels.getByText('Please add channels to start sharing')).toBeVisible();
    });

    await test.step('add channel', async () => {
        // * Verify title and subtitle
        await expect(sharedChannels.getByRole('heading', {name: 'Shared Channels'})).toBeVisible();
        await expect(
            sharedChannels.getByText(
                "A list of all the channels shared with your organization and channels you're sharing externally.",
            ),
        ).toBeVisible();

        // # Open the add channels dialog
        await sharedChannels.getByRole('button', {name: 'Add channels'}).click();

        const dialog = page.getByRole('dialog', {name: 'Select channels'});
        await expect(dialog.getByText('Please select a team and channels to share')).toBeVisible();

        // # Search for and pick the channel
        const search = dialog.getByRole('combobox', {name: 'Search and add channels'});
        await expect(search).toBeFocused();
        await search.pressSequentially(channel.display_name);
        await expect(page.getByRole('option', {name: new RegExp(channel.display_name)}).first()).toBeVisible();
        await page.keyboard.press('Enter');

        // # Share
        await dialog.getByRole('button', {name: 'Share'}).click();

        // * Verify the dialog closed
        await expect(dialog).not.toBeVisible();
    });

    await test.step('shared channels', async () => {
        // * Verify the tabs
        await expect(sharedChannels.getByRole('tab', {name: orgDisplayName})).toBeVisible();
        await expect(sharedChannels.getByRole('tab', {name: 'Your channels', selected: true})).toBeVisible();

        // * Verify the table headers
        const rows = sharedChannels.getByRole('table').getByRole('row');
        await expect(rows.first().getByRole('columnheader', {name: 'Name'})).toBeVisible();
        await expect(rows.first().getByRole('columnheader', {name: 'Current Team'})).toBeVisible();

        // * Verify the shared channel row
        await expect(rows.nth(1).getByRole('cell', {name: channel.display_name})).toBeVisible();
        await expect(rows.nth(1).getByRole('cell', {name: team.display_name})).toBeVisible();
    });

    await test.step('remove channel', async () => {
        // # Prompt to remove the channel
        await page.getByRole('table').getByRole('row').nth(1).getByRole('button', {name: 'Remove'}).click();

        // * Verify the remove prompt
        const dialog = page.getByRole('dialog', {name: 'Remove channel'});
        await expect(dialog.getByRole('heading', {name: 'Remove channel'})).toBeVisible();
        await expect(
            dialog.getByText('The channel will be removed from this connection and will no longer be shared with it.'),
        ).toBeVisible();

        // # Confirm
        await dialog.getByRole('button', {name: 'Remove'}).click();

        // * Verify no channels are shared
        await expect(page.getByRole('heading', {name: "You haven't shared any channels"})).toBeVisible();
    });

    await test.step('change display name and destination team', async () => {
        // * Verify there are no changes to save
        await expect(page.getByRole('button', {name: 'Save'})).toBeDisabled();

        // # Change the name and the team, then save
        await nameInput.fill(orgDisplayName2);
        await selectDestinationTeam(page, team2.display_name);
        await page.getByRole('button', {name: 'Save'}).click();

        // * Verify the saved name and team
        await expect(nameInput).toHaveValue(orgDisplayName2);
        await expect(teamInput).toHaveText(team2.display_name);
        await expect(page.getByRole('button', {name: 'Save'})).toBeDisabled();
    });

    await test.step('can go back', async () => {
        // # Go back to the list page
        await backLink.click();

        // * Verify the list page
        await expect(page.getByRole('heading', {name: 'Connected Workspaces'})).toBeVisible();
    });

    const row = page.getByRole('link', {name: orgDisplayName2});
    const rowMenuButton = row.getByRole('button', {name: `Connection options for ${orgDisplayName2}`});

    await test.step('connection row - basics', async () => {
        // # Open the connection detail, then go back
        await row.click();
        await backLink.click();

        // * Verify the connection status
        await expect(row.getByText('Connection Pending')).toBeVisible();

        // # Open the menu and click Edit
        await rowMenuButton.click();
        await page.getByRole('menu').getByRole('menuitem', {name: 'Edit'}).click();

        // # Go back to the list page
        await backLink.click();
    });

    await test.step('connection row - generate invitation', async () => {
        // # Open the menu and generate an invitation
        await rowMenuButton.click();
        await page.getByRole('menu').getByRole('menuitem', {name: 'Generate invitation code'}).click();

        await verifyInviteDialog(page, 'Invitation code');
    });

    await test.step('connection row - delete connection', async () => {
        // # Open the menu and prompt delete
        await rowMenuButton.click();
        await page.getByRole('menu').getByRole('menuitem', {name: 'Delete'}).click();

        // * Verify the delete dialog, then confirm
        const dialog = page.getByRole('dialog', {name: 'Delete secure connection'});
        await expect(dialog.getByRole('heading', {name: 'Delete secure connection'})).toBeVisible();
        await dialog.getByRole('button', {name: 'Yes, delete'}).click();

        // * Verify the connection is deleted and the dialog closed
        await expect(row).toHaveCount(0);
        await expect(dialog).not.toBeVisible();
    });
});
