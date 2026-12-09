// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a composer draft in the current channel is still there after a reload.
 */
test('MM-T4639 Persisting a draft in the current channel', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const draft = 'this is a test';

    // # Type a draft in Off-Topic and reload
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postCreate.writeMessage(draft);
    await pw.wait(pw.duration.one_sec);
    await page.reload();
    await channelsPage.toBeVisible();

    // * The draft is back in the composer
    await expect(channelsPage.centerView.postCreate.input).toHaveValue(draft);
});

/**
 * @objective Verify a draft left in another channel shows the draft icon after a reload and is restored when that channel is opened.
 */
test('MM-T4640 Persisting a draft in another channel', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const other = await adminClient.createPublicChannel(team.id, `Persist ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, other.id);
    const draft = 'this is another test';

    // # Type a draft in Off-Topic, then switch away
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.goToItem(other.name);
    await channelsPage.sidebarLeft.goToItem('off-topic');
    await channelsPage.centerView.postCreate.writeMessage(draft);
    await pw.wait(pw.duration.one_sec);
    await channelsPage.sidebarLeft.goToItem(other.name);

    // * The composer is empty and Off-Topic shows a draft icon.
    // Hovering a sidebar row hides its pencil, so move the pointer onto the channel header first.
    await channelsPage.centerView.header.title.hover();
    await expect(channelsPage.centerView.postCreate.input).toHaveValue('');
    await expect(channelsPage.sidebarLeft.draftIcon('off-topic')).toBeVisible();

    // # Reload
    await pw.wait(pw.duration.half_sec);
    await page.reload();
    await channelsPage.toBeVisible();

    // * The composer is still empty and the draft icon remains
    await channelsPage.centerView.header.title.hover();
    await expect(channelsPage.centerView.postCreate.input).toHaveValue('');
    await expect(channelsPage.sidebarLeft.draftIcon('off-topic')).toBeVisible();

    // # Return to Off-Topic
    await channelsPage.sidebarLeft.goToItem('off-topic');

    // * The draft is restored
    await expect(channelsPage.centerView.postCreate.input).toHaveValue(draft);
});

/**
 * @objective Verify a draft stored in the redux-persist v4 format is migrated into the composer.
 */
test('MM-T4641 Migration of drafts from redux-persist@4.0.0', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, `Migrate ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, channel.id);
    const draft = 'this is a migration test';

    // # Open Off-Topic so storage exists, then plant an old draft for the other channel
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.goToItem(channel.name);
    await channelsPage.sidebarLeft.goToItem('off-topic');
    await page.evaluate(
        async ({key, value}) => {
            await new Promise<void>((resolve, reject) => {
                const open = indexedDB.open('localforage');
                open.onerror = () => reject(open.error);
                open.onsuccess = () => {
                    const db = open.result;
                    const tx = db.transaction('keyvaluepairs', 'readwrite');
                    tx.objectStore('keyvaluepairs').put(value, key);
                    tx.oncomplete = () => {
                        db.close();
                        resolve();
                    };
                    tx.onerror = () => reject(tx.error);
                };
            });
        },
        {
            key: `reduxPersist:storage:draft_${channel.id}`,
            value: JSON.stringify({
                timestamp: new Date().toISOString(),
                value: {message: draft, fileInfos: [], uploadsInProgress: []},
            }),
        },
    );

    // # Reload so the old draft is migrated
    await page.reload();
    await channelsPage.toBeVisible();

    // * The other channel shows a draft icon
    await expect(channelsPage.sidebarLeft.draftIcon(channel.name)).toBeVisible();

    // # Open that channel
    await channelsPage.sidebarLeft.goToItem(channel.name);

    // * The migrated draft is in the composer
    await expect(channelsPage.centerView.postCreate.input).toHaveValue(draft);
});
