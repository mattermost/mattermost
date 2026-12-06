// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    basicOptions,
    disableCollapsedThreads,
    distinctOptions,
    expectEphemeral,
    menuAttachment,
    openChannel,
    openMenu,
    optionVisibleInList,
    postIncomingWebhook,
    pressEnterOnOption,
    requireWebhook,
    selectInput,
    setupMenuChannel,
    suggestionList,
    typeIntoMenu,
    type MenuOption,
} from './menu_helpers';

async function postMenu(
    webhookId: string,
    channelsPage: Awaited<ReturnType<typeof openChannel>>['channelsPage'],
    marker: string,
    options?: MenuOption[],
    dataSource?: 'users' | 'channels',
) {
    const menu = menuAttachment(marker, options, dataSource);
    await postIncomingWebhook(webhookId, menu.payload);
    const post = await channelsPage.centerView.getPostByText(menu.pretext);
    return {post, pretext: menu.pretext, text: `${marker} text ${dataSource ?? 'basic'}`};
}

/**
 * @objective Verify an interactive menu shows its pretext and text, and lists every option only after the field is opened.
 */
test('Interactive menu shows its pretext, text, and options', {tag: '@interactive_menu'}, async ({pw}) => {
    const {user, team, channel, webhook, token} = await setupMenuChannel(pw);

    // # Post a menu with three options
    const {channelsPage, page} = await openChannel(pw, user, team.name, channel.name);
    const {post, pretext, text} = await postMenu(webhook.id, channelsPage, `${token}-match`, basicOptions);

    // * Verify the attachment copy and a closed menu
    await expect(post.container.getByText(pretext)).toBeVisible();
    await expect(post.container.getByText(text)).toBeVisible();
    await expect(post.container.getByTestId('autoCompleteSelector')).toBeVisible();
    await expect(post.container.locator('.select-suggestion-container')).toBeVisible();
    await expect(suggestionList(page)).toHaveCount(0);

    // # Open the menu
    await openMenu(selectInput(post.container), page);

    // * Verify each option is listed, then close it
    const list = suggestionList(page);
    await expect(list.getByRole('option')).toHaveCount(basicOptions.length);
    for (const option of basicOptions) {
        await expect(list.getByRole('option', {name: option.text, exact: true})).toBeVisible();
    }
    await page.keyboard.press('Escape');
    await expect(list).toHaveCount(0);
});

/**
 * @objective Verify choosing a menu option shows that option in the field and posts an ephemeral confirmation.
 */
test(
    'MM-T1736 Selected option is displayed and an ephemeral message is posted',
    {tag: '@interactive_menu'},
    async ({pw, request}) => {
        await requireWebhook(request);
        const {user, team, adminClient, channel, webhook, token} = await setupMenuChannel(pw);
        await disableCollapsedThreads(adminClient);

        // # Post a menu and choose the first option by typing it
        const {channelsPage, page} = await openChannel(pw, user, team.name, channel.name);
        const {post} = await postMenu(webhook.id, channelsPage, `${token}-pick`, basicOptions);
        const input = selectInput(post.container);
        await typeIntoMenu(input, basicOptions[0].text);
        await pressEnterOnOption(input, page, basicOptions[0].text);

        // * Verify the field shows the option and the ephemeral confirms its value
        await expect(input).toHaveValue(basicOptions[0].text);
        await expect(suggestionList(page)).toHaveCount(0);
        await expectEphemeral(channelsPage, 'Ephemeral | select option: option1');
    },
);

/**
 * @objective Verify typing in the menu filters the list to the matching options.
 */
test('MM-T1743 Searching within the list of options', {tag: '@interactive_menu'}, async ({pw}) => {
    const options = [
        {text: 'SearchOption1', value: 'searchoption1'},
        {text: 'SearchOption2', value: 'searchoption2'},
        ...basicOptions,
    ];
    const {user, team, channel, webhook, token} = await setupMenuChannel(pw);

    // # Post a menu and type a prefix that matches two options
    const {channelsPage, page} = await openChannel(pw, user, team.name, channel.name);
    const {post} = await postMenu(webhook.id, channelsPage, `${token}-search`, options);
    await typeIntoMenu(selectInput(post.container), 'sea');

    // * Verify only the two matching options are listed
    const list = suggestionList(page);
    await expect(list.getByRole('option')).toHaveCount(2);
    await expect(list.getByRole('option', {name: options[0].text, exact: true})).toBeVisible();
    await expect(list.getByRole('option', {name: options[1].text, exact: true})).toBeVisible();
});

/**
 * @objective Verify a user menu tells the reader when the typed name matches nobody.
 */
test('MM-T1746 No items match feedback', {tag: '@interactive_menu'}, async ({pw}) => {
    const missing = `zzznomatch${pw.random.id()}zzz`;
    const {user, team, channel, webhook, token} = await setupMenuChannel(pw);

    // # Post a user menu and type a name that is not on the server
    const {channelsPage, page} = await openChannel(pw, user, team.name, channel.name);
    const {post} = await postMenu(webhook.id, channelsPage, `${token}-users`, undefined, 'users');
    await typeIntoMenu(selectInput(post.container), missing);

    // * Verify the menu says nothing matches
    await expect(suggestionList(page).locator('.suggestion-list__no-results')).toContainText(
        `No items match ${missing}`,
    );
});

/**
 * @objective Verify up and down keys move the highlight through the full option list.
 */
test('MM-T1742 Using up and down arrow keys to make a selection', {tag: '@interactive_menu'}, async ({pw}) => {
    const {user, team, channel, webhook, token} = await setupMenuChannel(pw);

    // # Post a menu and open it
    const {channelsPage, page} = await openChannel(pw, user, team.name, channel.name);
    const {post} = await postMenu(webhook.id, channelsPage, `${token}-arrows`, basicOptions);
    const input = selectInput(post.container);
    await openMenu(input, page);

    // # Move the highlight down one option at a time
    await input.press('ArrowDown');
    await expect(page.getByTestId('suggestion-selected')).toHaveText(basicOptions[1].text);
    await input.press('ArrowDown');

    // * Verify the third option is highlighted
    await expect(page.getByTestId('suggestion-selected')).toHaveText(basicOptions[2].text);

    // # Move up twice
    await input.press('ArrowUp');
    await input.press('ArrowUp');

    // * Verify the first option is highlighted
    await expect(page.getByTestId('suggestion-selected')).toHaveText(basicOptions[0].text);
});

/**
 * @objective Verify clicking the menu field opens the full list of options.
 */
test(
    'MM-T1740 Clicking the message attachment menu opens the list of selections',
    {tag: '@interactive_menu'},
    async ({pw}) => {
        const {user, team, channel, webhook, token} = await setupMenuChannel(pw);

        // # Post a menu
        const {channelsPage, page} = await openChannel(pw, user, team.name, channel.name);
        const {post} = await postMenu(webhook.id, channelsPage, `${token}-open`, basicOptions);

        // * Verify the list is closed
        await expect(suggestionList(page)).toHaveCount(0);

        // # Open the field
        await openMenu(selectInput(post.container), page);

        // * Verify every option is present
        const list = suggestionList(page);
        await expect(list.getByRole('option')).toHaveCount(basicOptions.length);
        for (const option of basicOptions) {
            await expect(list.getByRole('option', {name: option.text, exact: true})).toBeVisible();
        }

        // # Close the list
        await page.keyboard.press('Escape');
        await expect(list).toHaveCount(0);
    },
);

/**
 * @objective Verify Enter selects the highlighted match and the ephemeral message reports that value.
 */
test('MM-T1745 Enter selects the option', {tag: '@interactive_menu'}, async ({pw, request}) => {
    await requireWebhook(request);
    const selected = distinctOptions[5];
    const {user, team, adminClient, channel, webhook, token} = await setupMenuChannel(pw);
    await disableCollapsedThreads(adminClient);

    // # Post a menu, filter to Mango, and press Enter
    const {channelsPage, page} = await openChannel(pw, user, team.name, channel.name);
    const {post} = await postMenu(webhook.id, channelsPage, `${token}-enter`, distinctOptions);
    const input = selectInput(post.container);
    await typeIntoMenu(input, selected.text);

    // * Verify the filtered list keeps Mango and Mango Raw only
    const list = suggestionList(page);
    await expect(list.getByRole('option', {name: distinctOptions[0].text, exact: true})).toHaveCount(0);
    await expect(list.getByRole('option', {name: selected.text, exact: true})).toBeVisible();
    await expect(list.getByRole('option', {name: distinctOptions[6].text, exact: true})).toBeVisible();

    // # Confirm the highlight
    await pressEnterOnOption(input, page, selected.text);

    // * Verify the field shows Mango and the ephemeral reports its value
    await expect(list).toHaveCount(0);
    await expect(input).toHaveValue(selected.text);
    await expectEphemeral(channelsPage, 'Ephemeral | select option: mango');
});

/**
 * @objective Verify a long option list scrolls, hiding the options at the other end.
 */
test('MM-T1741 Long lists of selections are scrollable', {tag: '@interactive_menu'}, async ({pw}) => {
    const manyOptions = Array.from({length: 40}, (_, index) => {
        const label = `Item ${String(index).padStart(2, '0')}`;
        return {text: label, value: label};
    });
    const {user, team, channel, webhook, token} = await setupMenuChannel(pw);

    // # Post a long menu and open it
    const {channelsPage, page} = await openChannel(pw, user, team.name, channel.name);
    const {post} = await postMenu(webhook.id, channelsPage, `${token}-scroll`, manyOptions);
    await openMenu(selectInput(post.container), page);
    const list = suggestionList(page);
    await expect(list.getByRole('option')).toHaveCount(manyOptions.length);

    // # Scroll to the bottom of the list
    await list.evaluate((element) => {
        element.scrollTop = element.scrollHeight;
    });

    // * Verify the last options are in view and the first are not
    const last = manyOptions.length - 1;
    await expect.poll(() => optionVisibleInList(list, manyOptions[0].text)).toBe(false);
    await expect.poll(() => optionVisibleInList(list, manyOptions[1].text)).toBe(false);
    await expect.poll(() => optionVisibleInList(list, manyOptions[last].text)).toBe(true);
    await expect.poll(() => optionVisibleInList(list, manyOptions[last - 1].text)).toBe(true);

    // # Scroll back to the top
    await list.evaluate((element) => {
        element.scrollTop = 0;
    });

    // * Verify the first options are in view and the last are not
    await expect.poll(() => optionVisibleInList(list, manyOptions[last].text)).toBe(false);
    await expect.poll(() => optionVisibleInList(list, manyOptions[last - 1].text)).toBe(false);
    await expect.poll(() => optionVisibleInList(list, manyOptions[0].text)).toBe(true);
    await expect.poll(() => optionVisibleInList(list, manyOptions[1].text)).toBe(true);

    // # Close the list
    await page.keyboard.press('Escape');
    await expect(list).toHaveCount(0);
});
