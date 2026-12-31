// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

/**
 * System Console -> Environment -> Database
 */
export default class DatabaseSettings {
    readonly container: Locator;

    readonly queryTimeoutInput: Locator;
    readonly maxOpenConnsInput: Locator;
    readonly minimumHashtagLengthInput: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.queryTimeoutInput = container.getByTestId('queryTimeoutinput');
        this.maxOpenConnsInput = container.getByTestId('maxOpenConnsinput');
        this.minimumHashtagLengthInput = container.getByTestId('minimumHashtagLengthinput');
    }

    async goto() {
        await this.container.page().goto('/admin_console/environment/database');
    }
}
