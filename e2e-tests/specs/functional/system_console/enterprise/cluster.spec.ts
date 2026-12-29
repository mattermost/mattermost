// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, patchConfigWithRestore, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

async function setup(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminUser, adminClient} = await pw.initSetup();

    const {page} = await pw.testBrowser.login(adminUser);
    await page.goto('/admin_console/environment/high_availability');
    return {page, adminClient};
}

/**
 * @objective Verify the Gossip encryption setting shows its label and help text, defaults to true and reflects a config change after reload.
 */
test('SC25050 Can change Gossip Encryption', {tag: '@system_console'}, async ({pw}) => {
    const {page, adminClient} = await setup(pw);

    const setting = page.getByTestId('EnableGossipEncryption');
    await setting.scrollIntoViewIfNeeded();
    await expect(setting).toBeVisible();

    // * Verify the label and help text
    await expect(setting.getByText('Enable Gossip encryption:')).toBeVisible();
    await expect(
        setting.getByText('When true, all communication through the gossip protocol will be encrypted.'),
    ).toBeVisible();

    // * Verify gossip encryption is true by default
    await expect(page.locator('#EnableGossipEncryptiontrue')).toBeChecked();

    // # Enable gossip encryption through the API and reload
    const restore = await patchConfigWithRestore(adminClient, {
        ClusterSettings: {Enable: true, EnableGossipEncryption: true},
    });
    try {
        await page.reload();

        // * Verify gossip encryption is still true
        await expect(page.getByTestId('EnableGossipEncryption')).toBeVisible();
        await expect(page.locator('#EnableGossipEncryptiontrue')).toBeChecked();
    } finally {
        await restore();
    }
});

/**
 * @objective Verify the Gossip compression setting shows its label and help text and reflects a config change after reload.
 */
test('Can change Gossip Compression', {tag: '@system_console'}, async ({pw}) => {
    const {page, adminClient} = await setup(pw);

    const setting = page.getByTestId('EnableGossipCompression');
    await setting.scrollIntoViewIfNeeded();
    await expect(setting).toBeVisible();

    // * Verify the label and help text
    await expect(setting.getByText('Enable Gossip compression:')).toBeVisible();
    await expect(
        setting.getByText(
            'When true, all communication through the gossip protocol will be compressed. It is recommended to keep this flag disabled.',
        ),
    ).toBeVisible();

    // * Verify gossip compression is true by default
    await expect(page.locator('#EnableGossipCompressiontrue')).toBeChecked();

    // # Disable gossip compression through the API and reload
    const restore = await patchConfigWithRestore(adminClient, {
        ClusterSettings: {Enable: true, EnableGossipCompression: false},
    });
    try {
        await page.reload();

        // * Verify gossip compression is now false
        await expect(page.getByTestId('EnableGossipCompression')).toBeVisible();
        await expect(page.locator('#EnableGossipCompressionfalse')).toBeChecked();
    } finally {
        await restore();
    }
});
