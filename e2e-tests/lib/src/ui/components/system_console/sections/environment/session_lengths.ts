// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

/**
 * System Console -> Environment -> Session Lengths
 */
export default class SessionLengths {
    readonly container: Locator;

    readonly extendWithActivityTrue: Locator;
    readonly extendWithActivityFalse: Locator;
    readonly idleTimeoutSetting: Locator;
    readonly idleTimeoutInput: Locator;
    readonly webSessionLengthInput: Locator;
    readonly mobileSessionLengthInput: Locator;
    readonly ssoSessionLengthInput: Locator;
    readonly sessionCacheInput: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.extendWithActivityTrue = container.locator('#extendSessionLengthWithActivitytrue');
        this.extendWithActivityFalse = container.locator('#extendSessionLengthWithActivityfalse');
        this.idleTimeoutSetting = container.locator('#sessionIdleTimeoutInMinutes');
        this.idleTimeoutInput = container.locator('#sessionIdleTimeoutInMinutesinput');
        this.webSessionLengthInput = container.locator('#sessionLengthWebInHours');
        this.mobileSessionLengthInput = container.locator('#sessionLengthMobileInHours');
        this.ssoSessionLengthInput = container.locator('#sessionLengthSSOInHours');
        this.sessionCacheInput = container.locator('#sessionCacheInMinutes');
    }

    async goto() {
        await this.container.page().goto('/admin_console/environment/session_lengths');
    }

    /** The Extend session length with activity radio for the given value. */
    extendWithActivity(value: boolean): Locator {
        return value ? this.extendWithActivityTrue : this.extendWithActivityFalse;
    }

    /** A setting of the page by its key, e.g. sessionLengthWebInHours. */
    setting(key: string): Locator {
        return this.container.getByTestId(key);
    }

    /** The help text of a setting of the page by its key. */
    settingHelpText(key: string): Locator {
        return this.container.getByTestId(`${key}help-text`);
    }
}
