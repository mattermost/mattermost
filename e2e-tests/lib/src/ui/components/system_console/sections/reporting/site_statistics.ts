// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

/**
 * System Console -> Reporting -> System Statistics
 */
export default class SiteStatistics {
    readonly container: Locator;

    readonly loadingText: Locator;
    readonly statRows: Locator;
    readonly detailsExpander: Locator;
    readonly totalActiveUsersTitle: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.loadingText = container.page().getByText('Loading');
        this.statRows = container.locator('.admin-console__content .row');
        this.detailsExpander = container.getByTestId('details-expander');
        this.totalActiveUsersTitle = container.getByTestId('totalActiveUsersTitle');
    }

    async goto() {
        await this.container.page().goto('/admin_console/reporting/system_analytics');
    }

    /** A statistic card title, value or chart, found by its test id. */
    stat(testId: string): Locator {
        return this.container.getByTestId(testId);
    }

    /** The `<html>` element, whose `lang` shows the language the console was rendered in. */
    get documentRoot(): Locator {
        return this.container.page().locator('html');
    }

    /** The date labels a line chart was rendered with. */
    async chartLabels(testId: string) {
        return this.stat(testId).getAttribute('data-labels');
    }

    /** Whether the title text of a card is cut off (wider than the space it has). */
    async isTitleTruncated(testId: string) {
        return this.stat(testId).evaluate((el) => {
            const span = el.childNodes[0] as HTMLElement;
            return span.scrollWidth > span.clientWidth;
        });
    }

    /** The number shown by a statistic card, with the thousands separators dropped. */
    async readCount(testId: string): Promise<number> {
        const text = (await this.stat(testId).textContent()) ?? '';
        return Number.parseInt(text.replace(/[^\d]/g, ''), 10);
    }

    async openDetails() {
        await this.detailsExpander.click();
    }
}
