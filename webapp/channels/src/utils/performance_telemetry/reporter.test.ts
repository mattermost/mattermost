// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';
import {onCLS, onFCP, onINP, onLCP} from 'web-vitals/attribution';

import {Client4} from '@mattermost/client';

import configureStore from 'store';

import {reset as resetUserAgent, setPlatform, set as setUserAgent} from 'tests/helpers/user_agent_mocks';
import {waitForObservations} from 'tests/performance_mock';
import {DesktopAppAPI} from 'utils/desktop_api';

import PerformanceReporter from './reporter';

import {markAndReport, measureAndReport} from '.';

jest.mock('web-vitals/attribution');

const siteUrl = 'http://localhost:8065';

// These tests are good to have, but they're incredibly unreliable in CI. These should be uncommented when making
// changes to this code.
// eslint-disable-next-line no-only-tests/no-only-tests
describe.skip('PerformanceReporter', () => {
    afterEach(() => {
        performance.clearMarks();
        performance.clearMeasures();
    });

    // Skip this test because it's flaky
    // eslint-disable-next-line no-only-tests/no-only-tests
    test.skip('should report measurements to the server as histograms', async () => {
        const {reporter, sendBeacon} = newTestReporter();
        reporter.observe();

        expect(sendBeacon).not.toHaveBeenCalled();

        performance.mark('testMarkA');
        performance.mark('testMarkB');

        measureAndReport({
            name: 'testMeasureA',
            startMark: 'testMarkA',
            endMark: 'testMarkB',
        });

        await waitForObservations();

        performance.mark('testMarkC');

        measureAndReport({
            name: 'testMeasureB',
            startMark: 'testMarkA',
            endMark: 'testMarkC',
        });
        measureAndReport({
            name: 'testMeasureC',
            startMark: 'testMarkB',
            endMark: 'testMarkC',
        });

        await waitForObservations();

        expect(reporter.handleObservations).toHaveBeenCalled();

        await waitForReport();

        expect(sendBeacon).toHaveBeenCalled();
        expect(sendBeacon.mock.calls[0][0]).toEqual(siteUrl + '/api/v4/client_perf');
        const report = JSON.parse(await (sendBeacon.mock.calls[0][1] as Blob).text());
        expect(report).toMatchObject({
            histograms: [
                {
                    metric: 'testMeasureA',
                },
                {
                    metric: 'testMeasureB',
                },
                {
                    metric: 'testMeasureC',
                },
            ],
        });
        expect(report.start).toEqual(Math.min(report.histograms[0].timestamp, report.histograms[1].timestamp, report.histograms[2].timestamp));
        expect(report.end).toEqual(Math.max(report.histograms[0].timestamp, report.histograms[1].timestamp, report.histograms[2].timestamp));
        expect(report.histograms[0].timestamp).toBeDefined();
        expect(report.histograms[1].timestamp).toBeDefined();
        expect(report.histograms[2].timestamp).toBeDefined();

        reporter.disconnect();
    });

    test('should report some marks to the server as counters', async () => {
        const {reporter, sendBeacon} = newTestReporter();
        reporter.observe();

        expect(sendBeacon).not.toHaveBeenCalled();

        performance.mark('notReportedA');
        performance.mark('notReportedB');

        markAndReport('reportedA');
        markAndReport('reportedB');
        markAndReport('reportedA');
        markAndReport('reportedA');

        await waitForObservations();

        expect(reporter.handleObservations).toHaveBeenCalled();

        const timestamp = Date.now();

        await waitForReport();

        expect(sendBeacon).toHaveBeenCalled();
        expect(sendBeacon.mock.calls[0][0]).toEqual(siteUrl + '/api/v4/client_perf');
        const report = JSON.parse(await (sendBeacon.mock.calls[0][1] as Blob).text());
        expect(report).toMatchObject({
            counters: [
                {
                    metric: 'reportedA',
                    value: 3,
                },
                {
                    metric: 'reportedB',
                    value: 1,
                },
            ],
        });
        expect(report.start).toBeGreaterThanOrEqual(timestamp);
        expect(report.end).toBeGreaterThanOrEqual(timestamp);
        expect(report.start).toEqual(report.end);

        reporter.disconnect();
    });

    test('should report longtasks to the server as counters', async () => {
        const {reporter, sendBeacon} = newTestReporter();
        reporter.observe();

        expect(sendBeacon).not.toHaveBeenCalled();

        // Node doesn't support longtask entries, and I can't find a way to inject them directly, so we have to fake some
        const entries = {
            getEntries: () => [
                {
                    entryType: 'longtask',
                    duration: 140,
                },
                {
                    entryType: 'longtask',
                    duration: 68,
                },
                {
                    entryType: 'longtask',
                    duration: 86,
                },
            ],
            getEntriesByName: jest.fn(),
            getEntriesByType: jest.fn(),
        } as unknown as PerformanceObserverEntryList;

        reporter.handleObservations(entries);

        await waitForReport();

        expect(sendBeacon).toHaveBeenCalled();
        expect(sendBeacon.mock.calls[0][0]).toEqual(siteUrl + '/api/v4/client_perf');
        const report = JSON.parse(await (sendBeacon.mock.calls[0][1] as Blob).text());
        expect(report).toMatchObject({
            counters: [
                {
                    metric: 'long_tasks',
                    value: 3,
                },
            ],
        });

        reporter.disconnect();
    });

    test('should report web vitals to the server as histograms', async () => {
        const {reporter, sendBeacon} = newTestReporter();
        reporter.observe();

        expect(sendBeacon).not.toHaveBeenCalled();

        const onCLSCallback = (onCLS as jest.Mock).mock.calls[0][0];
        onCLSCallback({name: 'CLS', value: 100});
        const onFCPCallback = (onFCP as jest.Mock).mock.calls[0][0];
        onFCPCallback({name: 'FCP', value: 1800});

        await waitForReport();

        expect(sendBeacon).toHaveBeenCalled();
        expect(sendBeacon.mock.calls[0][0]).toEqual(siteUrl + '/api/v4/client_perf');
        let report = JSON.parse(await (sendBeacon.mock.calls[0][1] as Blob).text());
        expect(report).toMatchObject({
            histograms: [
                {
                    metric: 'CLS',
                    value: 100,
                },
                {
                    metric: 'FCP',
                    value: 1800,
                },
            ],
        });

        sendBeacon.mockClear();

        const onINPCallback = (onINP as jest.Mock).mock.calls[0][0];
        onINPCallback({name: 'INP', value: 200});
        const onLCPCallback = (onLCP as jest.Mock).mock.calls[0][0];
        onLCPCallback({name: 'LCP', value: 2500, entries: []});

        await waitForReport();

        expect(sendBeacon).toHaveBeenCalled();
        expect(sendBeacon.mock.calls[0][0]).toEqual(siteUrl + '/api/v4/client_perf');
        report = JSON.parse(await (sendBeacon.mock.calls[0][1] as Blob).text());
        expect(report).toMatchObject({
            histograms: [
                {
                    metric: 'INP',
                    value: 200,
                },
                {
                    metric: 'LCP',
                    value: 2500,
                },
            ],
        });

        reporter.disconnect();
    });

    test('should not report anything there is no data to report', async () => {
        const {reporter, sendBeacon} = newTestReporter();
        reporter.observe();

        expect(sendBeacon).not.toHaveBeenCalled();

        await waitForObservations();

        expect(reporter.handleObservations).not.toHaveBeenCalled();

        await waitForReport();

        expect(reporter.maybeSendReport).toHaveBeenCalled();
        expect(sendBeacon).not.toHaveBeenCalled();

        reporter.disconnect();
    });

    test('should not report anything if EnableClientMetrics is false', async () => {
        const {reporter, sendBeacon} = newTestReporter(false);
        reporter.observe();

        expect(sendBeacon).not.toHaveBeenCalled();

        markAndReport('reportedA');

        await waitForObservations();

        expect(reporter.handleObservations).toHaveBeenCalled();

        await waitForReport();

        expect(reporter.maybeSendReport).toHaveBeenCalled();
        expect(sendBeacon).not.toHaveBeenCalled();

        reporter.disconnect();
    });

    test('should not report anything if the user is not logged in', async () => {
        const {reporter, sendBeacon} = newTestReporter(true, false);
        reporter.observe();

        expect(sendBeacon).not.toHaveBeenCalled();

        markAndReport('reportedA');

        await waitForObservations();

        expect(reporter.handleObservations).toHaveBeenCalled();

        await waitForReport();

        expect(reporter.maybeSendReport).toHaveBeenCalled();
        expect(sendBeacon).not.toHaveBeenCalled();

        reporter.disconnect();
    });

    test('should report user agent and platform', async () => {
        setPlatform('MacIntel');
        setUserAgent('Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:124.0) Gecko/20100101 Firefox/124.0');

        const {reporter, sendBeacon} = newTestReporter();
        reporter.observe();

        markAndReport('reportedA');

        await waitForObservations();

        expect(reporter.handleObservations).toHaveBeenCalled();

        await waitForReport();

        expect(sendBeacon).toHaveBeenCalled();
        expect(sendBeacon.mock.calls[0][0]).toEqual(siteUrl + '/api/v4/client_perf');
        const report = JSON.parse(await (sendBeacon.mock.calls[0][1] as Blob).text());
        expect(report).toMatchObject({
            labels: {
                agent: 'firefox',
                platform: 'macos',
            },
        });

        reporter.disconnect();

        resetUserAgent();
    });

    test('should fall back to making a fetch request if a beacon cannot be sent', async () => {
        const {
            client,
            reporter,
            sendBeacon,
        } = newTestReporter();
        reporter.observe();

        sendBeacon.mockReturnValue(false);
        const mock = nock(client.getBaseRoute()).
            post('/client_perf').
            reply(200);

        expect(sendBeacon).not.toHaveBeenCalled();
        expect(mock.isDone()).toBe(false);

        markAndReport('reportedA');

        await waitForObservations();

        expect(reporter.handleObservations).toHaveBeenCalled();

        await waitForReport();

        expect(sendBeacon).toHaveBeenCalled();
        expect(mock.isDone()).toBe(true);

        reporter.disconnect();
    });
});

describe('PerformanceReporter.disconnect', () => {
    test('should stop reporting web vitals once disconnected', () => {
        const {reporter, sendBeacon} = newTestReporter();
        reporter.observe();

        const onCLSCallback = (onCLS as jest.Mock).mock.calls.at(-1)[0];

        reporter.disconnect();

        // web-vitals has no way to unregister a callback, so a reporter left behind by an unmounted
        // component keeps being handed metrics after it has been disconnected.
        onCLSCallback({name: 'CLS', value: 100});
        reporter.maybeSendReport();

        expect(sendBeacon).not.toHaveBeenCalled();
    });
});

describe('PerformanceReporter.sendReport content-type', () => {
    const sampleReport = {
        version: '0.1.0' as const,
        labels: {platform: 'other' as const, agent: 'other' as const},
        start: 1000,
        end: 2000,
        counters: [{metric: 'test_counter', value: 1, timestamp: 1500}],
        histograms: [],
    };

    test('should pass a Blob with application/json type to sendBeacon', () => {
        const {reporter, sendBeacon} = newTestReporter();

        (reporter as any).sendReport(sampleReport);

        expect(sendBeacon).toHaveBeenCalledTimes(1);
        const [url, body] = sendBeacon.mock.calls[0];
        expect(url).toContain('/api/v4/client_perf');
        expect(body).toBeInstanceOf(Blob);
        expect((body as Blob).type).toBe('application/json');
    });

    test('should send a Blob whose content is valid JSON matching the report', async () => {
        const {reporter, sendBeacon} = newTestReporter();

        (reporter as any).sendReport(sampleReport);

        const blob = sendBeacon.mock.calls[0][1] as Blob;
        const text = await new Promise<string>((resolve, reject) => {
            const reader = new FileReader();
            reader.onload = () => resolve(reader.result as string);
            reader.onerror = reject;
            reader.readAsText(blob);
        });
        const parsed = JSON.parse(text);
        expect(parsed).toMatchObject(sampleReport);
    });

    test('should include Content-Type application/json header in fallback fetch', () => {
        const {reporter, sendBeacon} = newTestReporter();
        sendBeacon.mockReturnValue(false);

        const fetchSpy = jest.spyOn(global, 'fetch').mockImplementation(() => Promise.resolve({} as Response));

        (reporter as any).sendReport(sampleReport);

        expect(fetchSpy).toHaveBeenCalledWith(
            expect.stringContaining('/api/v4/client_perf'),
            expect.objectContaining({
                method: 'POST',
                headers: expect.objectContaining({'Content-Type': 'application/json'}),
            }),
        );

        fetchSpy.mockRestore();
    });
});

describe('PerformanceReporter INP labels', () => {
    function reportINP(attribution?: {interactionType?: string}) {
        const {reporter} = newTestReporter();
        const internals = reporter as unknown as {
            handleWebVital: (metric: unknown) => void;
            histogramMeasures: Array<{metric: string; value: number; labels?: Record<string, string>}>;
        };

        internals.handleWebVital({name: 'INP', value: 200, attribution});

        return internals.histogramMeasures;
    }

    test('should label INP with the interaction type when it is available', () => {
        const measures = reportINP({interactionType: 'pointer'});

        expect(measures).toHaveLength(1);
        expect(measures[0]).toMatchObject({metric: 'INP', value: 200, labels: {interaction: 'pointer'}});
    });

    test.each([
        ['attribution is missing', undefined],
        ['interactionType is undefined', {}],
    ])('should not add labels to INP when %s', (_, attribution) => {
        const measures = reportINP(attribution);

        expect(measures).toHaveLength(1);
        expect(measures[0].metric).toBe('INP');
        expect(measures[0].labels).toBeUndefined();
    });
});

describe('PerformanceReporter LCP labels', () => {
    function reportLCP(attribution?: {target?: string; lcpEntry?: {element: Element | null}}) {
        const {reporter} = newTestReporter();
        const internals = reporter as unknown as {
            handleWebVital: (metric: unknown) => void;
            histogramMeasures: Array<{metric: string; value: number; labels?: Record<string, string>}>;
        };

        internals.handleWebVital({name: 'LCP', value: 1200, attribution});

        return internals.histogramMeasures;
    }

    test('should label LCP with the region of the element it was attributed to', () => {
        const post = document.createElement('div');
        post.className = 'post__content';
        const element = document.createElement('p');
        post.appendChild(element);

        const measures = reportLCP({target: '#post_1/content', lcpEntry: {element}});

        expect(measures).toHaveLength(1);
        expect(measures[0]).toMatchObject({metric: 'LCP', value: 1200, labels: {region: 'post'}});
    });

    test('should record LCP without labels when its target is not a valid selector', () => {
        const measures = reportLCP({target: '#user_management/system_roles'});

        expect(measures).toHaveLength(1);
        expect(measures[0].metric).toBe('LCP');
        expect(measures[0].labels).toBeUndefined();
    });
});

class TestPerformanceReporter extends PerformanceReporter {
    public sendBeacon: jest.Mock = jest.fn(() => true);
    public reportPeriodBase = 10;
    public reportPeriodJitter = 0;

    public handleObservations = jest.fn(super.handleObservations);

    public maybeSendReport = jest.fn(super.maybeSendReport);
}

function newTestReporter(telemetryEnabled = true, loggedIn = true) {
    const client = new Client4();
    client.setUrl(siteUrl);

    const reporter = new TestPerformanceReporter(client, configureStore({
        entities: {
            general: {
                config: {
                    EnableClientMetrics: String(telemetryEnabled),
                },
            },
            users: {
                currentUserId: loggedIn ? 'currentUserId' : '',
            },
        },
    }), new DesktopAppAPI());

    return {
        client,
        reporter,
        sendBeacon: reporter.sendBeacon,
    };
}

function waitForReport() {
    // Reports are set every 10ms by default
    return new Promise((resolve) => setTimeout(resolve, 10));
}
