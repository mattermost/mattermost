// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

/**
 * System Console -> Site Configuration -> File Sharing and Downloads
 */
export default class FileSharingAndDownloads {
    readonly container: Locator;

    readonly allowFileSharing: Locator;
    readonly allowFileUploadsOnMobile: Locator;
    readonly allowFileDownloadsOnMobile: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.allowFileSharing = container.getByText('Allow File Sharing');
        this.allowFileUploadsOnMobile = container.getByText('Allow File Uploads on Mobile');
        this.allowFileDownloadsOnMobile = container.getByText('Allow File Downloads on Mobile');
    }
}
