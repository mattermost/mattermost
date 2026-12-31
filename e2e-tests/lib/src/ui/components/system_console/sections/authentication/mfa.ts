// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import {saveAndWaitForSettled, saveSettingButton} from '@/ui/components/system_console/base_components';

/**
 * System Console -> Authentication -> MFA
 */
export default class MfaSettings {
    readonly container: Locator;

    readonly header: Locator;
    readonly enableTrue: Locator;
    readonly enableFalse: Locator;
    readonly enforceTrue: Locator;
    readonly enforceFalse: Locator;
    readonly saveButton: Locator;

    constructor(container: Locator) {
        this.container = container;
        this.header = container.getByText('Multi-factor Authentication', {exact: true});
        this.enableTrue = container.getByTestId('ServiceSettings.EnableMultifactorAuthenticationtrue');
        this.enableFalse = container.getByTestId('ServiceSettings.EnableMultifactorAuthenticationfalse');
        this.enforceTrue = container.getByTestId('ServiceSettings.EnforceMultifactorAuthenticationtrue');
        this.enforceFalse = container.getByTestId('ServiceSettings.EnforceMultifactorAuthenticationfalse');
        this.saveButton = saveSettingButton(container);
    }

    async toBeVisible() {
        await expect(this.header).toBeVisible();
    }

    async save() {
        await saveAndWaitForSettled(this.saveButton);
    }
}
