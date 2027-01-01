// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {waitForNextPaint} from 'tests/performance_mock';

import {measureAndReportOnNextPaint} from '.';

function setHidden(hidden: boolean) {
    Object.defineProperty(document, 'hidden', {configurable: true, get: () => hidden});
    document.dispatchEvent(new Event('visibilitychange'));
}

describe('measureAndReportOnNextPaint', () => {
    afterEach(() => {
        setHidden(false);
        performance.clearMarks();
        performance.clearMeasures();
    });

    test('should end the measure after the next paint, from a start mark cleared right after the call', async () => {
        const startMark = performance.mark('testStart');

        measureAndReportOnNextPaint({name: 'testMeasure', startMark: 'testStart', labels: {fresh: 'true'}});
        performance.clearMarks('testStart');
        const calledAt = performance.now();

        expect(performance.getEntriesByName('testMeasure', 'measure')).toHaveLength(0);

        await waitForNextPaint();

        const measures = performance.getEntriesByName('testMeasure', 'measure') as PerformanceMeasure[];
        expect(measures).toHaveLength(1);
        expect(measures[0].startTime).toBe(startMark.startTime);
        expect(measures[0].startTime + measures[0].duration).toBeGreaterThan(calledAt);
        expect(measures[0].detail).toEqual({labels: {fresh: 'true'}, report: true});
    });

    test('should start from the latest start mark', async () => {
        performance.mark('testStart');
        const latest = performance.mark('testStart');

        measureAndReportOnNextPaint({name: 'testMeasure', startMark: 'testStart'});
        await waitForNextPaint();

        const measures = performance.getEntriesByName('testMeasure', 'measure');
        expect(measures).toHaveLength(1);
        expect(measures[0].startTime).toBe(latest.startTime);
    });

    test('should not measure without a start mark', async () => {
        measureAndReportOnNextPaint({name: 'testMeasure', startMark: 'testStart'});
        await waitForNextPaint();

        expect(performance.getEntriesByName('testMeasure', 'measure')).toHaveLength(0);
    });

    test('should not measure when the page is hidden', async () => {
        performance.mark('testStart');
        setHidden(true);

        measureAndReportOnNextPaint({name: 'testMeasure', startMark: 'testStart'});
        await waitForNextPaint();

        expect(performance.getEntriesByName('testMeasure', 'measure')).toHaveLength(0);
    });

    test('should not measure when the page is hidden before the next paint', async () => {
        performance.mark('testStart');

        measureAndReportOnNextPaint({name: 'testMeasure', startMark: 'testStart'});
        setHidden(true);
        setHidden(false);
        await waitForNextPaint();

        expect(performance.getEntriesByName('testMeasure', 'measure')).toHaveLength(0);
    });
});
