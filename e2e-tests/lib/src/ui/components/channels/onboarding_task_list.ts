// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The onboarding task list button shown at the bottom of the sidebar of a new user.
 */
export default class OnboardingTaskList {
    readonly container: Locator;

    readonly actionButton: Locator;
    readonly closeIcon: Locator;

    constructor(container: Locator) {
        this.container = container;

        // The webapp marks the button with a data-cy attribute only.
        this.actionButton = container.locator('[data-cy=onboarding-task-list-action-button]');
        this.closeIcon = this.actionButton.locator('i.icon-close');
    }

    async toBeVisible() {
        await expect(this.actionButton).toBeVisible();
    }

    /**
     * Closes the task list when it is open. The button shows a close icon while the list is open.
     */
    async closeIfOpen() {
        await this.toBeVisible();
        if ((await this.closeIcon.count()) > 0) {
            await this.actionButton.click();
        }
    }
}
