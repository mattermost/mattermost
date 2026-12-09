// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    menuAttachment,
    openChannel,
    postIncomingWebhook,
    selectInput,
    setupMenuChannel,
    suggestionList,
    typeIntoMenu,
    type MenuOption,
} from './menu_helpers';

const searchOptions: MenuOption[] = [
    {text: 'SearchOption1', value: 'searchoption1'},
    {text: 'SearchOption2', value: 'searchoption2'},
    {text: 'Option 1', value: 'option1'},
    {text: 'Option 2', value: 'option2'},
    {text: 'Option 3', value: 'option3'},
];

/**
 * @objective Verify up and down keys move the highlight through a filtered interactive-menu search.
 */
test(
    'MM-T1744 Using up and down keys to make a selection from search results',
    {tag: '@interactive_menu'},
    async ({pw}) => {
        const {user, team, channel, webhook, token} = await setupMenuChannel(pw);
        const menu = menuAttachment(`${token}-keys`, searchOptions);

        // # Post a menu and filter it to the two search options
        const {channelsPage, page} = await openChannel(pw, user, team.name, channel.name);
        await postIncomingWebhook(webhook.id, menu.payload);
        const post = await channelsPage.centerView.getPostByText(menu.pretext);
        const input = selectInput(post.container);
        await typeIntoMenu(input, 'sea');

        // * Verify both matches are listed and the first is highlighted
        const list = suggestionList(page);
        await expect(list.getByRole('option')).toHaveCount(2);
        await expect(list.getByRole('option', {name: searchOptions[0].text, exact: true})).toHaveClass(
            /suggestion--selected/,
        );
        await expect(list.getByRole('option', {name: searchOptions[1].text, exact: true})).not.toHaveClass(
            /suggestion--selected/,
        );

        // # Move the highlight down
        await input.press('ArrowDown');

        // * Verify the second match is highlighted
        await expect(list.getByRole('option', {name: searchOptions[0].text, exact: true})).not.toHaveClass(
            /suggestion--selected/,
        );
        await expect(list.getByRole('option', {name: searchOptions[1].text, exact: true})).toHaveClass(
            /suggestion--selected/,
        );

        // # Move the highlight back up
        await input.press('ArrowUp');

        // * Verify the first match is highlighted again
        await expect(list.getByRole('option', {name: searchOptions[0].text, exact: true})).toHaveClass(
            /suggestion--selected/,
        );
        await expect(list.getByRole('option', {name: searchOptions[1].text, exact: true})).not.toHaveClass(
            /suggestion--selected/,
        );
    },
);
