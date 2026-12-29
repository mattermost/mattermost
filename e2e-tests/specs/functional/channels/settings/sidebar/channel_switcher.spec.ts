// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

const HINT = 'Type to find a channel. Use UP/DOWN to browse, ENTER to select, ESC to dismiss.';

/**
 * @objective Verify Cmd/Ctrl+Shift+L closes the channel switcher and moves focus to the post textbox.
 */
test(
    'Cmd/Ctrl+Shift+L closes Channel Switch modal and sets focus to post textbox',
    {tag: '@account_setting'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Open the channel switcher
        await channelsPage.centerView.postCreate.input.press('ControlOrMeta+k');

        // * The channel switcher hint is visible
        await expect(page.getByText(HINT)).toBeVisible();

        // # Press Cmd/Ctrl+Shift+L in the switcher
        await channelsPage.findChannelsModal.input.press('ControlOrMeta+Shift+l');

        // * The switcher is closed and the post textbox is focused
        await expect(channelsPage.findChannelsModal.container).not.toBeVisible();
        await expect(channelsPage.centerView.postCreate.input).toBeFocused();
    },
);

/**
 * @objective Verify Cmd/Ctrl+Shift+M closes the channel switcher and opens Recent Mentions.
 */
test(
    'Cmd/Ctrl+Shift+M closes Channel Switch modal and sets focus to mentions',
    {tag: '@account_setting'},
    async ({pw}) => {
        const {team, user, userClient} = await pw.initSetup();

        // # Set the user's notification props
        await userClient.patchMe({notify_props: {first_name: 'false', mention_keys: user.username}} as any);

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Open the channel switcher
        await channelsPage.centerView.postCreate.input.press('ControlOrMeta+k');

        // * The channel switcher hint is visible
        await expect(page.getByText(HINT)).toBeVisible();

        // # Press Cmd/Ctrl+Shift+M in the switcher
        await channelsPage.findChannelsModal.input.press('ControlOrMeta+Shift+m');

        // * The switcher is closed and Recent Mentions is open
        await expect(channelsPage.findChannelsModal.container).not.toBeVisible();
        await expect(channelsPage.sidebarRight.container).toContainText('Recent Mentions');
    },
);
