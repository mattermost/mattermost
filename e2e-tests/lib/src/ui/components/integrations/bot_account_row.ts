// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import IntegrationsListItem from './integrations_list_item';

/**
 * One bot account row of Integrations > Bot Accounts, with its access token controls.
 */
export default class BotAccountRow extends IntegrationsListItem {
    readonly createTokenButton: Locator;
    readonly tokenDescriptionInput: Locator;
    readonly closeButton: Locator;
    readonly tokenIds: Locator;
    readonly disableAction: Locator;
    readonly enableAction: Locator;
    readonly disableButton: Locator;
    readonly enableButton: Locator;

    constructor(container: Locator) {
        super(container);

        this.createTokenButton = container.getByRole('button', {name: 'Create New Token'});
        this.tokenDescriptionInput = container.getByLabel('Token Description:');
        this.closeButton = container.getByRole('button', {name: 'Close'});
        this.tokenIds = container.getByText(/Token ID:/);
        this.disableAction = container.getByText('Disable', {exact: true}).first();
        this.enableAction = container.getByText('Enable', {exact: true}).first();
        this.disableButton = container.getByRole('button', {name: 'Disable'});
        this.enableButton = container.getByRole('button', {name: 'Enable'});
    }
}
