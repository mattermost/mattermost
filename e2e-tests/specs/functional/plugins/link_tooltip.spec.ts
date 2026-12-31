// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the demo plugin's custom link tooltip appears when a link in a post is hovered and goes away on Escape.
 */
test('MM-T3422 Link tooltips fade in and out with an animation', {tag: ['@channels', '@plugins']}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    await pw.ensureDemoPlugin();

    // # Enable the settings the demo plugin needs, restoring them afterwards
    const config = await adminClient.getConfig();
    const restore = {
        ServiceSettings: {EnableGifPicker: config.ServiceSettings.EnableGifPicker},
        FileSettings: {EnablePublicLink: config.FileSettings.EnablePublicLink},
        PluginSettings: {Enable: config.PluginSettings.Enable},
    };
    await adminClient.patchConfig({
        PluginSettings: {Enable: true},
        ServiceSettings: {EnableGifPicker: true},
        FileSettings: {EnablePublicLink: true},
    });

    try {
        // # Open a channel and post a link
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        // (the demo plugin only shows its tooltip for example.com and its subdomains)
        const url = 'www.example.com';
        await channelsPage.postMessage(url);
        const lastPost = await channelsPage.getLastPost();
        await expect(lastPost.container).toContainText(url);

        // # Hover over the plugin link (the tooltip also opens on keyboard focus, but a scripted focus() does not count
        // as one). The post may re-render its link right after it appears, which drops a hover made too early, so the
        // pointer is moved away and back until the tooltip shows.
        // (the custom tooltip has appeared once the hover is done)
        const {demoPluginLinkTooltip} = channelsPage;
        await demoPluginLinkTooltip.hoverLinkUntilVisible(lastPost.textWithin(url));

        // # Close the tooltip
        await demoPluginLinkTooltip.close();

        // * The custom tooltip has faded out
        await expect(demoPluginLinkTooltip.tooltip).not.toBeVisible();
    } finally {
        await adminClient.patchConfig(restore);
    }
});
