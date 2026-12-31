// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

/**
 * The True Up Review panel and its actions, which the statistics pages used to show.
 */
export default class TrueUpReview {
    readonly container: Locator;

    readonly title: Locator;
    readonly shareButton: Locator;
    readonly errorMessage: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.title = container.getByText('True Up Review');
        this.shareButton = container.getByText('Share to Mattermost');
        this.errorMessage = container.getByText('There was an issue sending your True Up Review. Please try again.');
    }
}
