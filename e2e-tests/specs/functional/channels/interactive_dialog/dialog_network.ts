// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page, Response} from '@playwright/test';

const SUBMIT_PATH = '/api/v4/actions/dialogs/submit';
const EXECUTE_PATH = '/api/v4/actions/dialogs/execute';

/**
 * Waits for a POST to the dialog submit API (submits, cancel notifications and source_url refreshes)
 * whose request body matches. Start it before the click that triggers the request.
 */
export function waitForDialogSubmitApi(page: Page, match: (body: any) => boolean = () => true): Promise<Response> {
    return page.waitForResponse((response) => {
        const request = response.request();
        if (request.method() !== 'POST' || !response.url().endsWith(SUBMIT_PATH)) {
            return false;
        }
        try {
            return match(request.postDataJSON());
        } catch {
            return false;
        }
    });
}

/** Waits for a dialog submit that is not a source_url refresh. */
export function waitForDialogSubmit(page: Page, match: (body: any) => boolean = () => true) {
    return waitForDialogSubmitApi(page, (body) => body.type !== 'refresh' && match(body));
}

/** Waits for a source_url refresh request. */
export function waitForDialogRefresh(page: Page, match: (body: any) => boolean = () => true) {
    return waitForDialogSubmitApi(page, (body) => body.type === 'refresh' && match(body));
}

/** Waits for a dialog action-button execute request. */
export function waitForDialogExecute(page: Page) {
    return page.waitForResponse(
        (response) => response.request().method() === 'POST' && response.url().endsWith(EXECUTE_PATH),
    );
}

/** Opens the react-select of the dialog field with this label and picks an option from the portaled menu. */
export async function pickDialogSelectOption(page: Page, label: string, optionText: string) {
    const modal = page.locator('#appsModal');
    await modal.locator('.form-group').filter({hasText: label}).locator("[id^='MultiInput_']").click();
    await page.getByRole('option', {name: optionText, exact: true}).click();
}
