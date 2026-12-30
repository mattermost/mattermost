// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

/**
 * System Console -> Integrations -> Integration Management
 */
export default class IntegrationManagement {
    readonly container: Locator;

    readonly enableOutgoingWebhooksTrue: Locator;
    readonly enableOutgoingWebhooksFalse: Locator;

    constructor(container: Locator) {
        this.container = container;

        // The radio ids are the setting key followed by the option value
        this.enableOutgoingWebhooksTrue = container.getByTestId('ServiceSettings.EnableOutgoingWebhookstrue');
        this.enableOutgoingWebhooksFalse = container.getByTestId('ServiceSettings.EnableOutgoingWebhooksfalse');
    }
}
