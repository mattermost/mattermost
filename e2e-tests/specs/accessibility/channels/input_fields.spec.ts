// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import type {Client4} from '@mattermost/client';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

async function setup(pw: PlaywrightExtended, {enableGuests = false} = {}) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, adminUser, team} = await pw.initSetup();
    const originalConfig = await adminClient.getConfig();
    const originalGuestsEnabled = originalConfig.GuestAccountsSettings?.Enable;
    const originalEmailInvitations = originalConfig.ServiceSettings?.EnableEmailInvitations;
    if (enableGuests) {
        // The invite input placeholder is 'Enter a name or email address' only when email invitations are enabled
        await adminClient.patchConfig({
            GuestAccountsSettings: {Enable: true},
            ServiceSettings: {EnableEmailInvitations: true},
        });
    }
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'accessibility', displayName: 'accessibility', unique: true}),
    );
    await adminClient.addToChannel(adminUser!.id, channel.id);

    const {channelsPage, page} = await pw.testBrowser.login(adminUser!);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    return {
        adminClient,
        team,
        channel,
        channelsPage,
        page,
        restore: () =>
            adminClient.patchConfig({
                GuestAccountsSettings: {Enable: originalGuestsEnabled},
                ServiceSettings: {EnableEmailInvitations: originalEmailInvitations},
            }),
    };
}

async function addUsersToChannel(
    pw: PlaywrightExtended,
    adminClient: Client4,
    teamId: string,
    channelId: string,
    count: number,
) {
    for (let i = 0; i < count; i++) {
        const user = await adminClient.createUser(await pw.random.user(), '', '');
        await adminClient.addToTeam(teamId, user.id);
        await adminClient.addToChannel(user.id, channelId);
    }
}

// Presses the key until the given control is focused (the toolbar can contain a varying number of plugin controls)
async function pressUntilFocused(page: Page, target: Locator, key = 'Tab', maxPresses = 6) {
    for (let i = 0; i < maxPresses; i++) {
        if (await target.evaluate((el) => el === document.activeElement)) {
            return;
        }
        await page.keyboard.press(key);
    }
}

async function expectSelected(options: Locator, input: Locator, index: number) {
    const option = options.nth(index);
    await expect(option).toBeVisible();
    const id = await option.getAttribute('id');
    expect(id).toBeTruthy();
    await expect(input).toHaveAttribute('aria-activedescendant', id!);
}

/**
 * @objective Verify accessibility support of the input fields in the Invite People flow.
 */
test(
    'MM-T1456 Verify Accessibility Support in Input fields in Invite People Flow',
    {tag: ['@accessibility', '@guest_accounts']},
    async ({pw}) => {
        const {channel, channelsPage, page, restore} = await setup(pw, {enableGuests: true});

        try {
            // # Open team menu and click 'Invite people'
            await channelsPage.sidebarLeft.teamMenuButton.click();
            await channelsPage.teamMenu.invitePeople.click();

            // # Click invite members if needed
            await page.locator('.InviteAs').getByTestId('inviteMembersLink').click();

            // * The copy invite link button is labelled
            await expect(page.getByTestId('InviteView__copyInviteLink')).toHaveAttribute(
                'aria-label',
                /^team invite link/i,
            );

            // * The Add or Invite People input is accessible
            const usersControl = page.locator('.users-emails-input__control');
            await expect(usersControl).toBeVisible();
            await expect(usersControl.locator('input')).toHaveAttribute('aria-label', 'Invite People');
            await expect(usersControl.locator('input')).toHaveAttribute('aria-autocomplete', 'list');
            await expect(usersControl.locator('.users-emails-input__placeholder')).toHaveText(
                'Enter a name or email address',
            );

            // # Click on the Invite Guests link
            await page.getByTestId('inviteGuestLink').click();

            // * The Invite People input is accessible
            await expect(usersControl).toBeVisible();
            await expect(usersControl.locator('input')).toHaveAttribute('aria-label', 'Invite People');
            await expect(usersControl.locator('input')).toHaveAttribute('aria-autocomplete', 'list');
            await expect(usersControl.locator('.users-emails-input__placeholder')).toHaveText(
                'Enter a name or email address',
            );

            // * The Search and Add Channels input is accessible
            const channelsControl = page.locator('.channels-input__control');
            await expect(channelsControl).toBeVisible();
            await expect(channelsControl.locator('input')).toHaveAttribute('aria-label', 'Search and Add Channels');
            await expect(channelsControl.locator('input')).toHaveAttribute('aria-autocomplete', 'list');
            await expect(channelsControl.locator('.channels-input__placeholder')).toHaveText(
                `e.g. ${channel.display_name}`,
            );
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify accessibility support (aria attributes and keyboard selection) in the search autocomplete.
 */
test(
    'MM-T1457 Verify Accessibility Support in Search Autocomplete',
    {tag: ['@accessibility', '@guest_accounts']},
    async ({pw}) => {
        const {adminClient, team, channel, channelsPage, page} = await setup(pw);

        // # Add at least five other users to the channel
        await addUsersToChannel(pw, adminClient, team.id, channel.id, 5);
        await page.reload();
        await channelsPage.toBeVisible();

        // # Open the search box
        await channelsPage.globalHeader.openSearch();
        const searchInput = channelsPage.searchBox.searchInput;

        // * The search input is described and labelled
        await expect(searchInput).toHaveAttribute('aria-describedby', 'searchbar-help-popup');
        await expect(searchInput).toHaveAttribute('aria-label', 'Search messages by keyword');
        await searchInput.focus();
        await expect(channelsPage.searchBox.searchHints).toBeVisible();

        const options = channelsPage.searchBox.container.getByRole('option');

        // # Trigger the user autocomplete
        await searchInput.fill('from:');
        await expect(options.first()).toBeVisible();
        await page.keyboard.press('ArrowDown');
        await page.keyboard.press('ArrowDown');

        // * The third suggestion is active
        await expectSelected(options, searchInput, 2);

        // # Press Down twice
        await page.keyboard.press('ArrowDown');
        await page.keyboard.press('ArrowDown');
        await expectSelected(options, searchInput, 4);

        // # Press Up
        await page.keyboard.press('ArrowUp');
        await expectSelected(options, searchInput, 3);

        // # Trigger the channel autocomplete
        await searchInput.fill('in:');
        await expect(options.first()).toBeVisible();
        await page.keyboard.press('ArrowDown');
        await page.keyboard.press('ArrowDown');
        await expectSelected(options, searchInput, 2);

        // # Press Up twice
        await page.keyboard.press('ArrowUp');
        await page.keyboard.press('ArrowUp');
        await expectSelected(options, searchInput, 0);
    },
);

/**
 * @objective Verify accessibility support (aria attributes and keyboard selection) in the message autocomplete.
 */
test(
    'MM-T1455 Verify Accessibility Support in Message Autocomplete',
    {tag: ['@accessibility', '@guest_accounts']},
    async ({pw}) => {
        const {adminClient, team, channel, channelsPage, page} = await setup(pw);

        // # Add another user to the channel
        await addUsersToChannel(pw, adminClient, team.id, channel.id, 1);
        await page.reload();
        await channelsPage.toBeVisible();

        const postCreate = channelsPage.centerView.postCreate;
        const input = postCreate.input;

        // * The post input has the expected placeholder
        await expect(input).toHaveAttribute('placeholder', `Write to ${channel.display_name}`);

        // # Trigger the user autocomplete
        await input.fill('@');
        await expect(postCreate.suggestionOptions.first()).toBeVisible();
        await page.keyboard.press('ArrowUp');
        await page.keyboard.press('ArrowUp');
        await page.keyboard.press('ArrowDown');

        // * The second suggestion is active
        await expectSelected(postCreate.suggestionOptions, input, 1);

        // # Down, Up, Up
        await page.keyboard.press('ArrowDown');
        await page.keyboard.press('ArrowUp');
        await page.keyboard.press('ArrowUp');
        await expectSelected(postCreate.suggestionOptions, input, 0);

        // # Trigger the channel autocomplete
        await input.fill('~');
        await expect(postCreate.suggestionOptions.first()).toBeVisible();
        await page.keyboard.press('ArrowDown');
        await page.keyboard.press('ArrowDown');
        await expectSelected(postCreate.suggestionOptions, input, 2);

        // # Down, Up, Up
        await page.keyboard.press('ArrowDown');
        await page.keyboard.press('ArrowUp');
        await page.keyboard.press('ArrowUp');
        await expectSelected(postCreate.suggestionOptions, input, 1);
    },
);

/**
 * @objective Verify accessibility support (focus order and labels of the formatting toolbar) in the main post input.
 */
test(
    'MM-T1458 Verify Accessibility Support in Main Post Input',
    {tag: ['@accessibility', '@guest_accounts']},
    async ({pw}) => {
        const {channel, channelsPage, page} = await setup(pw);
        const postCreate = channelsPage.centerView.postCreate;
        const cell = page.locator('#advancedTextEditorCell');

        // * The post input is a labelled textbox
        await expect(postCreate.input).toHaveAttribute('placeholder', `Write to ${channel.display_name}`);
        await expect(postCreate.input).toHaveAttribute('role', 'textbox');
        await postCreate.input.fill('test');

        // # Move focus from the bold button back to the preview button
        await cell.locator('#FormattingControl_bold').focus();
        await pressUntilFocused(page, cell.locator('#PreviewInputTextButton'), 'Shift+Tab');

        // * Tabbing walks through the toolbar controls in order
        const controls: Array<[string, string]> = [
            ['#PreviewInputTextButton', 'preview'],
            ['#FormattingControl_bold', 'bold'],
            ['#FormattingControl_italic', 'italic'],
            ['#FormattingControl_strike', 'strike through'],
            ['#FormattingControl_heading', 'heading'],
            ['#FormattingControl_link', 'link'],
            ['#FormattingControl_code', 'code'],
            ['#FormattingControl_quote', 'quote'],
            ['#FormattingControl_ul', 'bulleted list'],
            ['#FormattingControl_ol', 'numbered list'],
        ];
        for (const [selector, label] of controls) {
            const control = cell.locator(selector);
            await pressUntilFocused(page, control);
            await expect(control).toBeFocused();
            await expect(control).toHaveAttribute('aria-label', label);
        }

        // # Tab past any trailing toolbar controls to reach the + button
        await pressUntilFocused(page, postCreate.plusButton);

        // * The + button is focused and labelled
        await expect(postCreate.plusButton).toBeFocused();
        await expect(postCreate.plusButton).toHaveAttribute('aria-label', 'Message options');
        await page.keyboard.press('Tab');

        // * The send button is focused
        await expect(postCreate.sendMessageButton).toBeFocused();
    },
);

/**
 * @objective Verify accessibility support (focus order and overflow controls) in the RHS reply input.
 */
test(
    'MM-T1490 Verify Accessibility Support in RHS Input',
    {tag: ['@accessibility', '@guest_accounts']},
    async ({pw}) => {
        const {channelsPage, page} = await setup(pw);

        // # Post a message and open the thread in the RHS
        await channelsPage.postMessage(`hello${pw.random.id()}`);
        const post = await channelsPage.getLastPost();
        await post.reply();
        const rhs = channelsPage.sidebarRight;
        await rhs.toBeVisible();
        const reply = rhs.postCreate.input;

        // * The reply input is a labelled textbox
        await expect(reply).toHaveAttribute('placeholder', 'Reply to this thread...');
        await expect(reply).toHaveAttribute('role', 'textbox');
        await reply.focus();
        await reply.fill('test');
        await page.keyboard.press('Tab');

        // * Focus is on the preview button, then bold
        await expect(rhs.container.locator('#PreviewInputTextButton')).toBeFocused();
        await expect(rhs.container.locator('#PreviewInputTextButton')).toHaveAttribute('aria-label', 'preview');
        await pressUntilFocused(page, rhs.container.locator('#FormattingControl_bold'));
        await expect(rhs.container.locator('#FormattingControl_bold')).toBeFocused();
        await expect(rhs.container.locator('#FormattingControl_bold')).toHaveAttribute('aria-label', 'bold');

        // # Open the overflow controls
        const overflow = rhs.container.locator('#HiddenControlsButtonRHS_COMMENT');
        await overflow.focus();
        await overflow.click();

        // * The hidden controls are available through the overflow popover
        const hidden: Array<[string, string]> = [
            ['#FormattingControl_italic', 'italic'],
            ['#FormattingControl_strike', 'strike through'],
            ['#FormattingControl_heading', 'heading'],
            ['#FormattingControl_link', 'link'],
            ['#FormattingControl_code', 'code'],
            ['#FormattingControl_quote', 'quote'],
            ['#FormattingControl_ul', 'bulleted list'],
            ['#FormattingControl_ol', 'numbered list'],
        ];
        for (const [selector, label] of hidden) {
            await expect(rhs.container.locator(selector)).toHaveAttribute('aria-label', label);
        }

        // # Close the overflow popover
        await overflow.focus();
        await page.keyboard.press('Escape');
        await expect(rhs.container.locator('#FormattingControl_italic')).toHaveCount(0);

        // # Tab past any trailing toolbar controls to the + button
        await overflow.focus();
        await page.keyboard.press('Tab');
        await pressUntilFocused(page, rhs.postCreate.plusButton);

        // * The + button is focused and labelled
        await expect(rhs.postCreate.plusButton).toBeFocused();
        await expect(rhs.postCreate.plusButton).toHaveAttribute('aria-label', 'Message options');
        await page.keyboard.press('Tab');

        // * The Reply button is focused
        await expect(rhs.postCreate.sendMessageButton).toBeFocused();
    },
);
