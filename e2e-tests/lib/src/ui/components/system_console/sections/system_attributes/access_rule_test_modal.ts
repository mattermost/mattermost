// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

import {dialogWithText, modalCloseButton, searchInputIn} from './policy_modal';

import {isVisibleWithin} from '@/util';

export type TestAccessRuleResult = {
    totalMatches: number;
    matchingUsernames: string[];
    expectedUsersMatch: boolean;
    unexpectedUsersMatch: boolean;
};

/**
 * The "Test access rule" button of the policy editors and the "Access Rule Test Results" modal it opens,
 * which lists the users that match the rule.
 */
export default class AccessRuleTestModal {
    readonly page: Page;
    readonly testButton: Locator;
    readonly container: Locator;
    readonly searchInput: Locator;
    readonly userButtons: Locator;
    readonly closeButton: Locator;

    constructor(page: Page) {
        this.page = page;
        this.testButton = page.getByRole('button', {name: /test access rule/i});
        this.container = dialogWithText(page, 'Access Rule Test Results');
        this.searchInput = searchInputIn(this.container);
        this.userButtons = this.container.locator('.more-modal__name button, [class*="more-modal__name"] button');
        this.closeButton = modalCloseButton(this.container);
    }

    /** The "<n> ... members/total/match" count text in the modal. */
    get countText(): Locator {
        return this.container.locator('text=/\\d+.*(?:members|total|match)/i').first();
    }

    /** A "@username" entry in the (possibly filtered) result list. */
    userInResults(username: string): Locator {
        return this.container.locator(`text=@${username}`).first();
    }

    /**
     * Click "Test access rule" and verify which users match the policy.
     */
    async run(
        options: {
            expectedMatchingUsers?: string[]; // usernames that SHOULD match
            expectedNonMatchingUsers?: string[]; // usernames that should NOT match
            searchForUser?: string; // optional: search for a specific user in the modal
        } = {},
    ): Promise<TestAccessRuleResult> {
        const {page} = this;
        await expect(this.testButton).toBeVisible({timeout: 10_000});
        await expect(this.testButton).toBeEnabled({timeout: 15_000});
        await this.testButton.click();

        await this.container.waitFor({state: 'visible', timeout: 5000});

        await page.waitForTimeout(1000);
        let totalMatches = 0;

        const countText = await this.countText.textContent({timeout: 5000}).catch(() => null);

        if (countText) {
            const totalMatch = countText.match(/of\s*(\d+)\s*total/i);
            if (totalMatch) {
                totalMatches = parseInt(totalMatch[1], 10);
            } else {
                const matchesMatch = countText.match(/(\d+)\s*match/i);
                if (matchesMatch) {
                    totalMatches = parseInt(matchesMatch[1], 10);
                }
            }
        }

        const matchingUsernames: string[] = [];
        const count = await this.userButtons.count();

        for (let i = 0; i < count; i++) {
            const username = await this.userButtons.nth(i).textContent();
            if (username) {
                const cleanUsername = username.replace('@', '').trim();
                matchingUsernames.push(cleanUsername);
            }
        }

        if (options.searchForUser) {
            if (await isVisibleWithin(this.searchInput, 2000)) {
                await this.searchInput.fill(options.searchForUser);
                await page.waitForTimeout(500);
            }
        }

        let expectedUsersMatch = true;
        if (options.expectedMatchingUsers && options.expectedMatchingUsers.length > 0) {
            for (const expectedUser of options.expectedMatchingUsers) {
                if (await isVisibleWithin(this.searchInput, 2000)) {
                    await this.searchInput.fill(expectedUser);
                    await page.waitForTimeout(1000);

                    const isVisible = await isVisibleWithin(this.userInResults(expectedUser), 5000);

                    if (!isVisible) {
                        expectedUsersMatch = false;
                    }

                    await this.searchInput.fill('');
                    await page.waitForTimeout(500);
                }
            }
        }

        let unexpectedUsersMatch = false;
        if (options.expectedNonMatchingUsers && options.expectedNonMatchingUsers.length > 0) {
            for (const unexpectedUser of options.expectedNonMatchingUsers) {
                if (await isVisibleWithin(this.searchInput, 2000)) {
                    await this.searchInput.fill(unexpectedUser);
                    await page.waitForTimeout(500);

                    const isVisible = await isVisibleWithin(this.userInResults(unexpectedUser), 2000);

                    if (isVisible) {
                        unexpectedUsersMatch = true;
                    }

                    await this.searchInput.fill('');
                    await page.waitForTimeout(300);
                }
            }
        }

        if (await isVisibleWithin(this.closeButton, 1000)) {
            await this.closeButton.click();
            await page.waitForTimeout(500);
        } else {
            await page.keyboard.press('Escape');
            await page.waitForTimeout(500);
        }

        return {
            totalMatches,
            matchingUsernames,
            expectedUsersMatch,
            unexpectedUsersMatch,
        };
    }
}
