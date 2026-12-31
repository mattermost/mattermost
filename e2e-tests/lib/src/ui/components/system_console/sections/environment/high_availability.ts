// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * System Console -> Environment -> High Availability
 */
export default class HighAvailability {
    readonly container: Locator;

    readonly gossipEncryption: Locator;
    readonly gossipEncryptionTrue: Locator;
    readonly gossipCompression: Locator;
    readonly gossipCompressionTrue: Locator;
    readonly gossipCompressionFalse: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.gossipEncryption = container.getByTestId('EnableGossipEncryption');
        this.gossipEncryptionTrue = container.locator('#EnableGossipEncryptiontrue');
        this.gossipCompression = container.getByTestId('EnableGossipCompression');
        this.gossipCompressionTrue = container.locator('#EnableGossipCompressiontrue');
        this.gossipCompressionFalse = container.locator('#EnableGossipCompressionfalse');
    }

    /** A label or help text inside the Gossip encryption setting, found by its text. */
    gossipEncryptionText(text: string): Locator {
        return this.gossipEncryption.getByText(text);
    }

    /** A label or help text inside the Gossip compression setting, found by its text. */
    gossipCompressionText(text: string): Locator {
        return this.gossipCompression.getByText(text);
    }

    async goto() {
        await this.container.page().goto('/admin_console/environment/high_availability');
    }

    async reload() {
        await this.container.page().reload();
    }

    async toBeVisible() {
        await expect(this.gossipEncryption).toBeVisible();
    }
}
