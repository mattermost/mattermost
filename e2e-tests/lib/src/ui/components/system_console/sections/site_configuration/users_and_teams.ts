// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import {RadioSetting, saveSettingButton} from '../../base_components';

/**
 * System Console -> Site Configuration -> Users and Teams
 */
export default class UsersAndTeams {
    readonly container: Locator;

    readonly header: Locator;
    readonly useAnonymousURLs: RadioSetting;
    readonly saveButton: Locator;
    readonly lockTeammateNameDisplayHelpText: Locator;
    readonly teammateNameDisplayDropdown: Locator;
    readonly lockTeammateNameDisplayTrue: Locator;
    readonly lockTeammateNameDisplayFalse: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.header = container.getByText('Users and Teams', {exact: true});
        this.useAnonymousURLs = new RadioSetting(
            container.getByRole('group', {name: /Use anonymous channel and team URLs/i}),
        );
        this.saveButton = saveSettingButton(container);
        this.lockTeammateNameDisplayHelpText = container.getByTestId('TeamSettings.LockTeammateNameDisplayhelp-text');
        this.teammateNameDisplayDropdown = container.getByTestId('TeamSettings.TeammateNameDisplaydropdown');
        this.lockTeammateNameDisplayTrue = container.getByTestId('TeamSettings.LockTeammateNameDisplaytrue');
        this.lockTeammateNameDisplayFalse = container.getByTestId('TeamSettings.LockTeammateNameDisplayfalse');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
        await expect(this.header).toBeVisible();
    }

    async save() {
        await this.saveButton.click();
    }
}
