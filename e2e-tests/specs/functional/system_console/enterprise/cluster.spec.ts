// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, patchConfigWithRestore, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

async function setup(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminUser, adminClient} = await pw.initSetup();

    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const {highAvailability} = systemConsolePage;
    await highAvailability.goto();
    return {highAvailability, adminClient};
}

/**
 * @objective Verify the Gossip encryption setting shows its label and help text, defaults to true and reflects a config change after reload.
 */
test('SC25050 Can change Gossip Encryption', {tag: '@system_console'}, async ({pw}) => {
    const {highAvailability, adminClient} = await setup(pw);

    const setting = highAvailability.gossipEncryption;
    await setting.scrollIntoViewIfNeeded();
    await expect(setting).toBeVisible();

    // * Verify the label and help text
    await expect(highAvailability.gossipEncryptionText('Enable Gossip encryption:')).toBeVisible();
    await expect(
        highAvailability.gossipEncryptionText(
            'When true, all communication through the gossip protocol will be encrypted.',
        ),
    ).toBeVisible();

    // * Verify gossip encryption is true by default
    await expect(highAvailability.gossipEncryptionTrue).toBeChecked();

    // # Enable gossip encryption through the API and reload
    const restore = await patchConfigWithRestore(adminClient, {
        ClusterSettings: {Enable: true, EnableGossipEncryption: true},
    });
    try {
        await highAvailability.reload();

        // * Verify gossip encryption is still true
        await expect(highAvailability.gossipEncryption).toBeVisible();
        await expect(highAvailability.gossipEncryptionTrue).toBeChecked();
    } finally {
        await restore();
    }
});

/**
 * @objective Verify the Gossip compression setting shows its label and help text and reflects a config change after reload.
 */
test('Can change Gossip Compression', {tag: '@system_console'}, async ({pw}) => {
    const {highAvailability, adminClient} = await setup(pw);

    const setting = highAvailability.gossipCompression;
    await setting.scrollIntoViewIfNeeded();
    await expect(setting).toBeVisible();

    // * Verify the label and help text
    await expect(highAvailability.gossipCompressionText('Enable Gossip compression:')).toBeVisible();
    await expect(
        highAvailability.gossipCompressionText(
            'When true, all communication through the gossip protocol will be compressed. It is recommended to keep this flag disabled.',
        ),
    ).toBeVisible();

    // * Verify gossip compression is true by default
    await expect(highAvailability.gossipCompressionTrue).toBeChecked();

    // # Disable gossip compression through the API and reload
    const restore = await patchConfigWithRestore(adminClient, {
        ClusterSettings: {Enable: true, EnableGossipCompression: false},
    });
    try {
        await highAvailability.reload();

        // * Verify gossip compression is now false
        await expect(highAvailability.gossipCompression).toBeVisible();
        await expect(highAvailability.gossipCompressionFalse).toBeChecked();
    } finally {
        await restore();
    }
});
