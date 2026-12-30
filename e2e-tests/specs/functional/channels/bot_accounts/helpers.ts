// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {IntegrationsPage} from '@mattermost/playwright-lib';

/**
 * Removes the webpack dev-server error overlay, which can sit above the page and intercept clicks.
 */
export async function dismissWebpackOverlay(page: Page) {
    await new IntegrationsPage(page).dismissWebpackOverlay();
}
