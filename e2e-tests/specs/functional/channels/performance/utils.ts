// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page, TestInfo} from '@playwright/test';

import {expect} from '@mattermost/playwright-lib';

/**
 * Measures how long `action` takes, in the browser's own performance timeline, over several runs
 * and asserts the average stays within `upperLimit` milliseconds.
 *
 * `action` performs the interaction and waits for its visible outcome; `reset` returns the page to
 * the starting state before the next run. The result is attached to the test as a JSON file.
 */
export async function measurePerformance(
    page: Page,
    testInfo: TestInfo,
    name: string,
    upperLimit: number,
    action: () => Promise<void>,
    reset: () => Promise<void>,
    runs = 6,
) {
    const durations: number[] = [];

    for (let run = 0; run < runs; run++) {
        const start = `${name}_start_${run}`;
        const end = `${name}_end_${run}`;
        const measureName = `${name}_${run}`;

        await page.evaluate((markerName) => performance.mark(markerName), start);
        await action();
        const duration = await page.evaluate(
            ([startMarker, endMarker, measure]) => {
                performance.mark(endMarker);
                return performance.measure(measure, startMarker, endMarker).duration;
            },
            [start, end, measureName],
        );
        durations.push(duration);

        await reset();
    }

    const average = Math.round(durations.reduce((sum, duration) => sum + duration, 0) / runs);

    await testInfo.attach(`${name}.json`, {
        body: JSON.stringify({name, date: Date.now(), duration: average, durations, upperLimit}),
        contentType: 'application/json',
    });

    // Clean the marks
    await page.evaluate(() => {
        performance.clearMarks();
        performance.clearMeasures();
    });

    // * The average duration is within the upper limit
    expect(average, `[PERFORMANCE] ${name}: ${average}ms, upper limit ${upperLimit}ms`).toBeLessThanOrEqual(upperLimit);
}
