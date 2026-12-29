// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {CDPSession, Page, TestInfo} from '@playwright/test';

import {expect} from '@mattermost/playwright-lib';

const trackedMetrics = ['ScriptDuration', 'TaskDuration', 'LayoutDuration', 'RecalcStyleDuration', 'LayoutCount'];

async function getBrowserMetrics(session: CDPSession) {
    const {metrics} = await session.send('Performance.getMetrics');
    return Object.fromEntries(metrics.filter(({name}) => trackedMetrics.includes(name)).map((m) => [m.name, m.value]));
}

/**
 * Benchmarks a single interaction: runs `action` and attaches the browser's own cost of it to the test
 * as a JSON file. Wall time comes from the page's performance timeline (mark/measure); script, task,
 * layout and style-recalculation time come from the Chromium Performance domain, as deltas over the
 * action. Durations are reported in milliseconds.
 */
export async function benchmarkInteraction(page: Page, testInfo: TestInfo, name: string, action: () => Promise<void>) {
    const session = await page.context().newCDPSession(page);

    try {
        await session.send('Performance.enable');
        const before = await getBrowserMetrics(session);

        await page.evaluate((marker) => performance.mark(marker), `${name}_start`);
        await action();
        const duration = await page.evaluate(
            ([start, end, measure]) => {
                performance.mark(end);
                return performance.measure(measure, start, end).duration;
            },
            [`${name}_start`, `${name}_end`, name],
        );

        const after = await getBrowserMetrics(session);
        const cost = Object.fromEntries(
            trackedMetrics.map((metric) => {
                const delta = after[metric] - before[metric];
                return [metric, metric.endsWith('Duration') ? Math.round(delta * 1000 * 100) / 100 : delta];
            }),
        );

        await testInfo.attach(`${name}.json`, {
            body: JSON.stringify({name, date: Date.now(), duration, ...cost}),
            contentType: 'application/json',
        });

        // * The interaction was measured
        expect(duration).toBeGreaterThan(0);
    } finally {
        await page.evaluate(() => {
            performance.clearMarks();
            performance.clearMeasures();
        });
        await session.detach();
    }
}
