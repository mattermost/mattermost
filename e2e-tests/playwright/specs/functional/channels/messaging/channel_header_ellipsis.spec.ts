// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type ChannelsPage, type PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * @objective Verify a short and a long channel header render a leading quote and use an ellipsis when the text overflows.
 */
test(
    'MM-T88 An ellipsis indicates the channel header is too long - public or private channel Quote icon displays at beginning of channel header',
    {tag: '@messaging'},
    async ({pw}) => {
        // # An ellipsis indicates the channel header is too long - public or private channel Quote icon displays at beginning of channel header
        const {channelsPage} = await openFreshChannel(pw);

        // * A short quoted header renders a blockquote and ellipsis styles
        await setQuotedHeader(channelsPage, 'newheader');

        // * A long quoted header does the same
        await setQuotedHeader(channelsPage, 'newheader'.repeat(20));
    },
);

/**
 * @objective Verify a channel header that starts with a quote marker renders as a markdown quote.
 */
test('MM-T881_1 - Header: Markdown quote', {tag: '@messaging'}, async ({pw}) => {
    // * Verify the outcome
    const {channelsPage} = await openFreshChannel(pw);
    const header = 'This is a quote in the header';

    // # Save a quoted header
    await setQuotedHeader(channelsPage, header);
});

/**
 * @objective Verify a long direct-message header uses an ellipsis and its hover popover shows the full quote text.
 */
test('MM-T89 An ellipsis indicates the channel header is too long - DM', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const other = await pw.createNewUserProfile(adminClient, {prefix: 'dm-header'});
    await adminClient.addToTeam(team.id, other.id);
    await adminClient.createDirectChannel([user.id, other.id]);
    const header = `quote ${'newheader'.repeat(15)}`;

    // # Use compact message display and open the direct message
    await userClient.savePreferences(user.id, [
        {user_id: user.id, category: 'display_settings', name: 'message_display', value: 'compact'},
    ]);
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.goto(team.name, `@${other.username}`);
    await channelsPage.toBeVisible();

    // # Save a long quoted header
    await setQuotedHeader(channelsPage, header);

    // # Hover the header
    const description = channelsPage.centerView.header.container.locator('.header-description__text');
    await description.hover();

    // * The popover shows the full header text
    await expect(channelsPage.centerView.header.getHeaderTooltip(header)).toBeVisible();
});

async function openFreshChannel(pw: PlaywrightExtended) {
    const {adminClient, user, team} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, `Header ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.goToItem(channel.name);
    await channelsPage.toBeVisible();
    return {channelsPage};
}

async function setQuotedHeader(channelsPage: ChannelsPage, text: string) {
    // # Edit the channel header to a markdown quote
    const setHeader = channelsPage.centerView.channelIntro.getByRole('button', {name: 'Set header'});
    if (await setHeader.isVisible()) {
        await setHeader.click();
        await channelsPage.editChannelHeaderModal.setHeader(`>${text}`);
    } else {
        const channelSettings = await channelsPage.openChannelSettings();
        const infoSettings = await channelSettings.openInfoTab();
        await infoSettings.updateHeader(`>${text}`);
        await channelSettings.save();
        await channelSettings.close();
    }

    // * The header is a quote and clips with an ellipsis
    const description = channelsPage.centerView.header.container.locator('.header-description__text');
    await expect(description.locator('blockquote')).toBeVisible();
    await expect(description).toContainText(text);
    await expect(description).toHaveCSS('overflow', 'hidden');
    await expect(description).toHaveCSS('text-overflow', 'ellipsis');
}
