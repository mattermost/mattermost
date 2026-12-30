// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

import {dialogWithText, modalCloseButton, searchInputIn} from './policy_modal';

/**
 * The access-control sync jobs table of a policy editor and the "Job Details" / "Channel Membership
 * Changes" modals its rows open.
 */
export default class SyncJobs {
    readonly page: Page;

    readonly jobRows: Locator;
    readonly jobDetailsModal: Locator;
    readonly jobDetailsSearchInput: Locator;
    readonly membershipModal: Locator;

    constructor(page: Page) {
        this.page = page;

        this.jobRows = page.locator('tr.clickable');
        this.jobDetailsModal = dialogWithText(page, 'Job Details');
        this.jobDetailsSearchInput = searchInputIn(this.jobDetailsModal);
        this.membershipModal = dialogWithText(page, 'Channel Membership Changes');
    }

    private static closeButtonOf(modal: Locator): Locator {
        return modalCloseButton(modal);
    }

    /**
     * Reload the page and return the lowercased status cell of the newest job row, or 'no_jobs' when
     * the table has no rows. Racy under concurrent workers; prefer polling a known job id.
     */
    async reloadAndReadLatestStatus(): Promise<{status: string; raw: string} | null> {
        await this.page.reload();
        await this.page.waitForLoadState('networkidle');
        const latestJobRow = this.jobRows.first();
        if (!(await latestJobRow.isVisible({timeout: 3000}).catch(() => false))) {
            return null;
        }
        const raw = (await latestJobRow.locator('td').first().textContent()) ?? '';
        return {status: raw.trim().toLowerCase(), raw};
    }

    private async closeModal(modal: Locator) {
        const closeButton = SyncJobs.closeButtonOf(modal);
        if (await closeButton.isVisible({timeout: 1000})) {
            await closeButton.click();
            await this.page.waitForTimeout(500);
        } else {
            await this.page.keyboard.press('Escape');
            await this.page.waitForTimeout(500);
        }
    }

    /**
     * Open a job's details modal, search for a channel, and read its membership changes.
     */
    async getDetailsForChannel(jobRow: Locator, channelName: string): Promise<{added: number; removed: number}> {
        const {page} = this;
        // Click on the job row to open details modal
        await jobRow.click();
        await page.waitForTimeout(1000);

        // Wait for the Job Details modal to appear
        await this.jobDetailsModal.waitFor({state: 'visible', timeout: 5000});

        // Search for the channel
        await this.jobDetailsSearchInput.waitFor({state: 'visible', timeout: 3000});
        await this.jobDetailsSearchInput.fill(channelName);
        await page.waitForTimeout(1000);

        // Find and click the channel row to open Channel Membership Changes modal
        const channelRow = this.jobDetailsModal.locator(`text=${channelName}`).first();

        let added = 0;
        let removed = 0;

        if (await channelRow.isVisible({timeout: 3000})) {
            await channelRow.click();
            await page.waitForTimeout(1000);

            if (await this.membershipModal.isVisible({timeout: 3000})) {
                // Parse Added count from the tab: "Added (X)"
                const addedTab = this.membershipModal.locator('text=/Added \\(\\d+\\)/i').first();
                if (await addedTab.isVisible({timeout: 2000})) {
                    const addedText = await addedTab.textContent();
                    const addedMatch = addedText?.match(/Added\s*\((\d+)\)/i);
                    added = addedMatch ? parseInt(addedMatch[1], 10) : 0;
                }

                // Parse Removed count from the tab: "Removed (X)"
                const removedTab = this.membershipModal.locator('text=/Removed \\(\\d+\\)/i').first();
                if (await removedTab.isVisible({timeout: 2000})) {
                    const removedText = await removedTab.textContent();
                    const removedMatch = removedText?.match(/Removed\s*\((\d+)\)/i);
                    removed = removedMatch ? parseInt(removedMatch[1], 10) : 0;
                }

                // Close the Channel Membership Changes modal
                await this.closeModal(this.membershipModal);
            } else {
                // Fallback: parse from the row text
                const channelRowParent = channelRow.locator('..').locator('..');
                const countsText = await channelRowParent.textContent();

                const addedMatch = countsText?.match(/\+(\d+)/);
                const removedMatch = countsText?.match(/-(\d+)/);

                added = addedMatch ? parseInt(addedMatch[1], 10) : 0;
                removed = removedMatch ? parseInt(removedMatch[1], 10) : 0;
            }
        }

        // Close the Job Details modal
        await this.closeModal(this.jobDetailsModal);

        return {added, removed};
    }

    /**
     * Check both recent jobs if they have similar timestamps. This handles the case where two jobs are
     * created almost simultaneously.
     */
    async getDetailsFromRecentJobs(channelName: string): Promise<{added: number; removed: number}> {
        const jobCount = await this.jobRows.count();

        if (jobCount === 0) {
            return {added: 0, removed: 0};
        }

        // Get timestamps of first two jobs to check if they're close
        const job1Row = this.jobRows.nth(0);
        const job2Row = jobCount > 1 ? this.jobRows.nth(1) : null;

        // Get finish times from the rows (second column is Finish Time)
        const job1TimeText = await job1Row.locator('td').nth(1).textContent();

        let checkBothJobs = false;
        if (job2Row) {
            const job2TimeText = await job2Row.locator('td').nth(1).textContent();

            // Check if timestamps are within 2 minutes of each other
            // Parse times like "Jan 22, 2026 - 10:11 AM"
            if (job1TimeText && job2TimeText) {
                try {
                    const time1 = new Date(job1TimeText.replace(' - ', ' ')).getTime();
                    const time2 = new Date(job2TimeText.replace(' - ', ' ')).getTime();
                    const diffMs = Math.abs(time1 - time2);
                    const diffMinutes = diffMs / (1000 * 60);

                    if (diffMinutes <= 2) {
                        checkBothJobs = true;
                    }
                } catch {
                    checkBothJobs = true;
                }
            }
        }

        let totalAdded = 0;
        let totalRemoved = 0;

        // Check first job
        const job1Details = await this.getDetailsForChannel(job1Row, channelName);
        totalAdded = Math.max(totalAdded, job1Details.added);
        totalRemoved = Math.max(totalRemoved, job1Details.removed);

        // Check second job if timestamps are close
        if (checkBothJobs && job2Row) {
            // Need to wait for page to stabilize after closing previous modal
            await this.page.waitForTimeout(500);
            const job2Details = await this.getDetailsForChannel(job2Row, channelName);
            totalAdded = Math.max(totalAdded, job2Details.added);
            totalRemoved = Math.max(totalRemoved, job2Details.removed);
        }

        return {added: totalAdded, removed: totalRemoved};
    }
}
