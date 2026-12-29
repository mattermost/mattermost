// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

export const STATISTICS_URL = '/admin_console/reporting/system_analytics';

export async function readCount(page: Page, testId: string): Promise<number> {
    const text = (await page.getByTestId(testId).textContent()) ?? '';
    return Number.parseInt(text.replace(/[^\d]/g, ''), 10);
}
