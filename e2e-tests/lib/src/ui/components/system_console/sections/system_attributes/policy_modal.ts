// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

/**
 * Locators shared by the modals of the access control (ABAC) policy pages, which are found by their text and have no
 * test ids of their own.
 */

/** The dialog or modal whose text matches. */
export function dialogWithText(page: Page, text: string | RegExp): Locator {
    return page.locator('[role="dialog"], .modal').filter({hasText: text});
}

/** The search box of a modal or page (the first input whose placeholder mentions search). */
export function searchInputIn(scope: Page | Locator): Locator {
    return scope.locator('input[placeholder*="Search" i]').first();
}

/** The close button (aria-label, x or .close) of a modal. */
export function modalCloseButton(modal: Locator): Locator {
    return modal.locator('button[aria-label*="Close" i], button:has-text("×"), .close').first();
}
