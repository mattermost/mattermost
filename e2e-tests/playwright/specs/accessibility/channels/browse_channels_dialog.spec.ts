// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify accessibility support in Browse Channels Dialog screen
 */
test(
    'MM-T1467 Accessibility Support in Browse Channels Dialog screen',
    {tag: ['@accessibility', '@browse_channels']},
    async ({pw}) => {
        // # Skip test if no license
        await pw.skipIfNoLicense();

        // # Initialize setup
        const {team, user, adminClient} = await pw.initSetup();

        // # Create two channels with purposes for testing aria-label
        const channel1 = await adminClient.createChannel({
            team_id: team.id,
            name: 'accessibility-' + Date.now(),
            display_name: 'Accessibility',
            type: 'O',
            purpose: 'some purpose',
        });

        const channel2 = await adminClient.createChannel({
            team_id: team.id,
            name: 'z-accessibility-' + Date.now(),
            display_name: 'Z Accessibility',
            type: 'O',
            purpose: 'other purpose',
        });

        // # Log in as regular user
        const {page, channelsPage} = await pw.testBrowser.login(user);

        // # Visit town-square channel
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open the Browse Channels modal
        const dialog = await channelsPage.openBrowseChannelsModal();

        // * Verify the search input exists
        const searchInput = dialog.searchInput;
        await expect(searchInput).toBeVisible();

        // # Wait for channel list to load
        await dialog.toBeDoneLoading();

        // # Hide already joined channels
        const hideJoinedCheckbox = dialog.hideJoinedCheckbox;
        await hideJoinedCheckbox.click();

        // # Focus on Create Channel button and tab through elements
        // Tab order: Close → Search → Channel type filter → Hide Archived → Hide Joined → first channel's Join button
        const createChannelButton = dialog.createNewChannelButton;
        await createChannelButton.focus();
        await page.keyboard.press('Tab');
        await page.keyboard.press('Tab');
        await page.keyboard.press('Tab');
        await page.keyboard.press('Tab');
        await page.keyboard.press('Tab');
        await page.keyboard.press('Tab');

        // * Verify focus is on the first channel's Join button, not on the row
        await dialog.toHaveChannelAsNthResult(channel1.name, 0);
        const channel1AriaLabel = `${channel1.display_name.toLowerCase()}, ${channel1.purpose.toLowerCase()}`;
        const channel1Item = dialog.container.getByLabel(channel1AriaLabel);
        await expect(channel1Item).toBeVisible();
        await expect(channel1Item).not.toHaveAttribute('tabindex');
        const channel1Join = channel1Item.getByRole('button', {name: 'Join'});
        await expect(channel1Join).toBeFocused();
        await expect(channel1Join).toBeVisible();

        // # Press Tab again to move to next channel
        await page.keyboard.press('Tab');

        // * Verify focus moved to the next channel's Join button
        await dialog.toHaveChannelAsNthResult(channel2.name, 1);
        const channel2AriaLabel = `${channel2.display_name.toLowerCase()}, ${channel2.purpose.toLowerCase()}`;
        const channel2Join = dialog.container.getByLabel(channel2AriaLabel).getByRole('button', {name: 'Join'});
        await expect(channel2Join).toBeFocused();

        // # Join the second channel from the keyboard
        await page.keyboard.press('Enter');

        // * Verify the user joined the channel
        await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/${channel2.name}$`));
    },
);

/**
 * @objective Verify the Hide Joined checkbox in Browse Channels toggles with the Space key
 */
test(
    'MM-72682 Hide Joined checkbox in Browse Channels toggles with the Space key',
    {tag: ['@accessibility', '@browse_channels']},
    async ({pw}) => {
        // # Initialize setup
        const {team, user, adminClient} = await pw.initSetup();
        const channel = await adminClient.createChannel({
            team_id: team.id,
            name: 'hide-joined-' + Date.now(),
            display_name: 'Hide Joined Target',
            type: 'O',
        });

        // # Log in and open the Browse Channels modal
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const dialog = await channelsPage.openBrowseChannelsModal();
        await dialog.toBeDoneLoading();
        await expect(dialog.getChannelRow('Town Square')).toBeVisible();

        // # Focus Hide Joined and press Space
        await expect(dialog.hideJoinedCheckbox).not.toBeChecked();
        await dialog.hideJoinedCheckbox.focus();
        await dialog.hideJoinedCheckbox.press('Space');

        // * Verify the checkbox is checked and joined channels are hidden
        await expect(dialog.hideJoinedCheckbox).toBeChecked();
        await expect(dialog.getChannelRow('Town Square')).toHaveCount(0);
        await expect(dialog.getChannelRow(channel.display_name)).toBeVisible();

        // # Press Space again
        await dialog.hideJoinedCheckbox.press('Space');

        // * Verify joined channels are listed again
        await expect(dialog.hideJoinedCheckbox).not.toBeChecked();
        await expect(dialog.getChannelRow('Town Square')).toBeVisible();
    },
);

/**
 * @objective Verify the channel type options in the New Channel modal are a labelled radio group operable with arrow keys
 */
test(
    'MM-72682 New Channel modal exposes channel type as a radio group',
    {tag: ['@accessibility', '@browse_channels']},
    async ({pw}) => {
        // # Initialize setup
        const {team, user} = await pw.initSetup();

        // # Log in and open the New Channel modal
        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const newChannelModal = await channelsPage.openNewChannelModal();

        // * Verify the options are radios in a labelled group, with Public checked
        const group = newChannelModal.container.getByRole('radiogroup', {name: 'Channel type'});
        const publicOption = group.getByRole('radio', {name: /Public Channel/});
        const privateOption = group.getByRole('radio', {name: /Private Channel/});
        await expect(publicOption).toBeChecked();
        await expect(privateOption).not.toBeChecked();

        // # Focus the checked option and press ArrowRight
        await publicOption.focus();
        await page.keyboard.press('ArrowRight');

        // * Verify Private is now focused and checked
        await expect(privateOption).toBeFocused();
        await expect(privateOption).toBeChecked();
        await expect(publicOption).not.toBeChecked();

        // # Shift+Tab out of the group
        await page.keyboard.press('Shift+Tab');

        // * Verify focus left the group instead of stopping on the unchecked option
        await expect(publicOption).not.toBeFocused();
        await expect(privateOption).not.toBeFocused();
    },
);

/**
 * @objective Verify Browse Channels dialog passes accessibility scan and matches aria-snapshot
 */
test(
    'accessibility scan and aria-snapshot of Browse Channels dialog',
    {tag: ['@accessibility', '@browse_channels', '@snapshots']},
    async ({pw, axe}) => {
        // # Skip test if no license
        await pw.skipIfNoLicense();

        // # Initialize setup
        const {team, user} = await pw.initSetup();

        // # Log in as regular user
        const {page, channelsPage} = await pw.testBrowser.login(user);

        // # Visit town-square channel
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open the Browse Channels modal
        const dialog = await channelsPage.openBrowseChannelsModal();

        // * Verify aria snapshot of Browse Channels dialog
        await expect(dialog.container).toMatchAriaSnapshot(`
            - dialog "Browse Channels":
              - document:
                - heading "Browse Channels" [level=1]
                - button "Create New Channel"
                - button "Close"
                - textbox "Search Channels"
                - /text: \\d+ Results/
                - /status: \\d+ Results/
                - status: Channel type filter set to All
                - button "Channel type filter"
                - checkbox "Hide archived channels" [checked]
                - text: Hide Archived
                - checkbox "Hide joined channels"
                - text: Hide Joined
                - search
        `);

        // * Analyze the Browse Channels dialog for accessibility issues
        const accessibilityScanResults = await axe
            .builder(page, {disableColorContrast: true})
            .include('[role="dialog"]')
            .analyze();

        // * Should have no violations
        expect(accessibilityScanResults.violations).toHaveLength(0);
    },
);
