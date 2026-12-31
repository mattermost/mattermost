// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {
    expect,
    getAdminClient,
    installAndEnablePlugin,
    removePluginIfInstalled,
    restoreConfigSectionsAfterEach,
    test,
} from '@mattermost/playwright-lib';

const agendaPluginId = 'com.mattermost.agenda';
const agendaPluginUrl =
    'https://github.com/mattermost/mattermost-plugin-agenda/releases/download/v0.2.2/com.mattermost.agenda-0.2.2.tar.gz';

// The test enables plugins; put PluginSettings back and remove the plugin it installs
test.afterEach(async () => {
    const {adminClient} = await getAdminClient();
    await removePluginIfInstalled(adminClient, agendaPluginId);
});
// Registered after the removal so the plugin is removed while plugins are still enabled
restoreConfigSectionsAfterEach(['PluginSettings']);

/**
 * @objective Verify the slash command suggestion list stays visible after typing a plugin command followed by a space.
 */
test('MM-T2835 Slash command help stays visible for plugin', {tag: ['@integrations', '@plugin']}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();

    // # Enable plugins and install the Agenda plugin
    await adminClient.patchConfig({PluginSettings: {Enable: true}});
    await installAndEnablePlugin(adminClient, agendaPluginUrl, agendaPluginId);

    // # Visit the test channel as a regular user
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    const {postCreate} = channelsPage.centerView;

    // * The suggestion list is not visible
    await expect(postCreate.suggestionList).not.toBeVisible();

    // # Type "/agenda " with a trailing space
    await postCreate.typeMessage('/agenda ');

    // * The suggestion list is visible
    await expect(postCreate.suggestionList).toBeVisible();
});
