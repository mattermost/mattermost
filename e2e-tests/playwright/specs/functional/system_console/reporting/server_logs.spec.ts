// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {readFile} from 'node:fs/promises';

import type {Client4} from '@mattermost/client';

import {expect, test} from '@mattermost/playwright-lib';

// The layout of the logs query's date_from and date_to, which the server parses
const FILTER_DATE_LAYOUT = /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}\.\d{3} \+00:00$/;

const MINUTE_MS = 60 * 1000;

// A time in the logs query's date layout, which is ISO 8601 in UTC with a space for the T and the Z
function formatFilterDate(time: number): string {
    return new Date(time).toISOString().replace('T', ' ').replace('Z', ' +00:00');
}

/**
 * Write a uniquely identifiable entry to the server log.
 *
 * The client logs endpoint is the only way to put a known string into the server
 * log from a test. As a system admin the message is written at ERROR level, so it
 * passes the default INFO file log level.
 */
async function writeServerLogEntry(adminClient: Client4, marker: string) {
    adminClient.setEnableLogging(true);
    await adminClient.logClientError(marker);
}

test.describe('System Console - Reporting - Server Logs', () => {
    /**
     * @objective Verify the server logs page renders entries returned by the logs query API and
     * that search narrows them to a single matching entry.
     */
    test(
        'displays a newly written server log entry and narrows the list with search',
        {tag: ['@system_console', '@server_logs']},
        async ({pw}) => {
            const {adminUser, adminClient} = await pw.initSetup();
            const marker = `pw-log-${pw.random.id()}`;

            // # Write a uniquely identifiable entry to the server log
            await writeServerLogEntry(adminClient, marker);

            // # Log in as admin and go to the server logs page
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            await systemConsolePage.gotoServerLogs();
            await systemConsolePage.toBeVisible();

            const serverLogs = systemConsolePage.serverLogs;
            await serverLogs.toBeVisible();

            // * Verify the entry reaches the page. Reload until the server has flushed
            // it to the log file.
            await expect(async () => {
                await serverLogs.reloadButton.click();
                await expect(serverLogs.row(marker)).toBeVisible({timeout: 2000});
            }).toPass({timeout: 30000});

            // # Search for the entry
            await serverLogs.search(marker);

            // * Verify search narrows the list down to that entry alone
            await expect(serverLogs.rows).toHaveCount(1);
            await expect(serverLogs.row(marker)).toBeVisible();

            // # Clear the search
            await serverLogs.clearSearchButton.click();

            // * Verify the other entries come back
            await expect(serverLogs.rows).not.toHaveCount(1);
        },
    );

    /**
     * @objective Verify Download gives every entry of the log file that matches the filters, as the
     * lines are written in the file, and says the download is filtered.
     */
    test(
        'downloads the entries of the log file that match the filters',
        {tag: ['@system_console', '@server_logs']},
        async ({pw}) => {
            const {adminUser, adminClient} = await pw.initSetup();
            const marker = `pw-download-${pw.random.id()}`;

            // # Write two uniquely identifiable entries to the server log
            await writeServerLogEntry(adminClient, `${marker} first`);
            await writeServerLogEntry(adminClient, `${marker} second`);

            // # Log in as admin and go to the server logs page
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            await systemConsolePage.gotoServerLogs();
            const serverLogs = systemConsolePage.serverLogs;
            await serverLogs.toBeVisible();

            // * Verify the entries reach the page
            await expect(async () => {
                await serverLogs.reloadButton.click();
                await expect(serverLogs.row(`${marker} second`)).toBeVisible({timeout: 2000});
            }).toPass({timeout: 30000});

            // # On a cluster, pick a node that logged an entry, as only one node's log downloads
            if (await serverLogs.nodeMenuButton.isVisible()) {
                const node = await serverLogs.nodeName(serverLogs.row(`${marker} second`)).innerText();
                await serverLogs.selectNode(node);
            }

            // * Verify the button downloads the complete log file while nothing is filtered
            await expect(serverLogs.downloadButton).toHaveText('Download log file');

            // # Search for the entries
            await serverLogs.search(marker);
            await expect(serverLogs.row(`${marker} second`)).toBeVisible();

            // Behind a load balancer, the first entry may have been logged by another node
            const expected = [`${marker} first`, `${marker} second`];
            if ((await serverLogs.row(expected[0]).count()) === 0) {
                expected.shift();
            }
            await expect(serverLogs.rows).toHaveCount(expected.length);

            // * Verify the button says the download is filtered
            await expect(serverLogs.downloadButton).toHaveText('Download filtered log');

            // # Download
            const download = await serverLogs.download();

            // * Verify the file is named as filtered and holds the matching lines, in the order they were logged
            expect(download.suggestedFilename()).toMatch(/^mattermost_filtered_(.+_)?\d{8}T\d{6}Z\.log$/);
            const lines = (await readFile(await download.path(), 'utf8')).split('\n').filter((line) => line !== '');
            expect(lines.map((line) => JSON.parse(line).msg)).toEqual(
                expected.map((msg) => expect.stringContaining(msg)),
            );
            for (const line of lines) {
                expect(JSON.parse(line).level).toBe('error');
            }
        },
    );

    /**
     * @objective Verify live tail polls the server and renders entries written after the page
     * was loaded, without the admin triggering a reload.
     */
    test(
        'picks up a new server log entry while live tail is on, without a manual reload',
        {tag: ['@system_console', '@server_logs']},
        async ({pw}) => {
            const {adminUser, adminClient} = await pw.initSetup();

            // # Log in as admin and go to the server logs page
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            await systemConsolePage.gotoServerLogs();
            await systemConsolePage.toBeVisible();

            const serverLogs = systemConsolePage.serverLogs;
            await serverLogs.toBeVisible();

            // # Turn on live tail at the shortest poll interval
            const pollRequest = systemConsolePage.page.waitForRequest(
                (request) => request.url().includes('/api/v4/logs/query') && request.method() === 'POST',
            );
            await serverLogs.selectLiveTailInterval('Every 10 seconds');

            // * Verify live tail is on
            await expect(serverLogs.liveTailValue).toHaveValue('Every 10 seconds');

            // * Verify the poll asks every node at once, only for what was logged since the page loaded
            const body = (await pollRequest).postDataJSON();
            expect(body.server_names).toEqual([]);
            expect(body.date_from).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}\.\d{3} \+00:00$/);

            // # Write an entry only after the page has loaded, so it can only arrive by polling
            const marker = `pw-log-${pw.random.id()}`;
            await writeServerLogEntry(adminClient, marker);

            // * Verify the entry appears without the reload button being used, highlighted as new
            await expect(serverLogs.row(marker)).toBeVisible({timeout: 30000});
            await expect(serverLogs.row(marker)).toHaveClass(/LogRow--new/);
        },
    );

    /**
     * @objective Verify live tail holds new entries back while an entry is expanded, so the list
     * doesn't move, and shows them from the new entries button.
     */
    test(
        'holds new entries while an entry is expanded and shows them from the new entries button',
        {tag: ['@system_console', '@server_logs']},
        async ({pw}) => {
            test.setTimeout(pw.duration.two_min);

            const {adminUser, adminClient} = await pw.initSetup();
            const expandedMarker = `pw-log-${pw.random.id()}`;

            // # Write an entry to expand later
            await writeServerLogEntry(adminClient, expandedMarker);

            // # Log in as admin and go to the server logs page
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            await systemConsolePage.gotoServerLogs();
            await systemConsolePage.toBeVisible();

            const serverLogs = systemConsolePage.serverLogs;
            await serverLogs.toBeVisible();

            // # Wait for the entry to reach the page, then expand it
            await expect(async () => {
                await serverLogs.reloadButton.click();
                await expect(serverLogs.row(expandedMarker)).toBeVisible({timeout: 2000});
            }).toPass({timeout: 30000});
            await serverLogs.row(expandedMarker).click();
            await expect(serverLogs.row(expandedMarker)).toHaveClass(/LogRow--expanded/);

            // # Turn on live tail and write an entry that can only arrive by polling
            await serverLogs.selectLiveTailInterval('Every 10 seconds');
            const heldMarker = `pw-log-${pw.random.id()}`;
            await writeServerLogEntry(adminClient, heldMarker);

            // * Verify the new entry is held back behind the new entries button until it's clicked.
            // Other server activity can arrive in an earlier poll, so repeat until it's the marker.
            await expect(async () => {
                await expect(serverLogs.newEntriesButton).toBeVisible({timeout: 15000});
                await expect(serverLogs.row(heldMarker)).toHaveCount(0);
                await serverLogs.newEntriesButton.click();
                await expect(serverLogs.row(heldMarker)).toBeVisible({timeout: 1000});
            }).toPass({timeout: 45000});

            // * Verify the expanded entry is still expanded
            await expect(serverLogs.row(expandedMarker)).toHaveClass(/LogRow--expanded/);
        },
    );

    /**
     * @objective Verify a time range preset is sent to the logs query API in a format the server
     * accepts, and that recent entries survive the filter.
     */
    test(
        'applies a time range preset through the logs query API',
        {tag: ['@system_console', '@server_logs']},
        async ({pw}) => {
            const {adminUser, adminClient} = await pw.initSetup();
            const marker = `pw-log-${pw.random.id()}`;

            // # Write a uniquely identifiable entry to the server log
            await writeServerLogEntry(adminClient, marker);

            // # Log in as admin and go to the server logs page
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            await systemConsolePage.gotoServerLogs();
            await systemConsolePage.toBeVisible();

            const serverLogs = systemConsolePage.serverLogs;
            await serverLogs.toBeVisible();

            // # Wait for the entry to reach the page
            await expect(async () => {
                await serverLogs.reloadButton.click();
                await expect(serverLogs.row(marker)).toBeVisible({timeout: 2000});
            }).toPass({timeout: 30000});

            // # Apply the 5 minute preset
            const page = systemConsolePage.page;
            const queryRequest = page.waitForRequest(
                (request) => request.url().includes('/api/v4/logs/query') && request.method() === 'POST',
            );
            const queryResponse = page.waitForResponse((response) => response.url().includes('/api/v4/logs/query'));
            await serverLogs.selectDuration('Last 5 minutes');

            // * Verify the start is sent in the layout the server parses. An unparseable
            // date is silently dropped server side rather than rejected, so the response
            // status alone would not catch a format change. The end is left open so the
            // server ends the range at its own clock.
            const body = (await queryRequest).postDataJSON();
            expect(body.date_from).toMatch(FILTER_DATE_LAYOUT);
            expect(body.date_to).toBe('');
            expect((await queryResponse).status()).toBe(200);

            // * Verify the just-written entry is still listed under the 5 minute range
            await expect(serverLogs.row(marker)).toBeVisible();

            // # Clear the preset
            await serverLogs.selectDuration('All time');

            // * Verify the unfiltered list comes back
            await expect(serverLogs.rows.first()).toBeVisible();
        },
    );

    /**
     * @objective Verify a custom time range sends both bounds to the logs query API in a format
     * the server accepts.
     */
    test(
        'applies a custom time range through the logs query API',
        {tag: ['@system_console', '@server_logs']},
        async ({pw}) => {
            const {adminUser, adminClient} = await pw.initSetup();
            const marker = `pw-log-${pw.random.id()}`;

            // # Write a uniquely identifiable entry to the server log
            await writeServerLogEntry(adminClient, marker);

            // # Log in as admin and go to the server logs page
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            await systemConsolePage.gotoServerLogs();
            await systemConsolePage.toBeVisible();

            const serverLogs = systemConsolePage.serverLogs;
            await serverLogs.toBeVisible();

            // # Wait for the entry to reach the page
            await expect(async () => {
                await serverLogs.reloadButton.click();
                await expect(serverLogs.row(marker)).toBeVisible({timeout: 2000});
            }).toPass({timeout: 30000});

            // # Apply the default custom range, the last hour
            const page = systemConsolePage.page;
            const queryRequest = page.waitForRequest(
                (request) => request.url().includes('/api/v4/logs/query') && request.method() === 'POST',
            );
            const queryResponse = page.waitForResponse((response) => response.url().includes('/api/v4/logs/query'));
            const browserNow = () => page.evaluate(() => Date.now());
            const openedAt = await browserNow();
            await serverLogs.applyDefaultCustomRange();
            const appliedAt = await browserNow();

            // * Verify both bounds are sent in the layout the server parses
            const body = (await queryRequest).postDataJSON();
            expect(body.date_from).toMatch(FILTER_DATE_LAYOUT);
            expect(body.date_to).toMatch(FILTER_DATE_LAYOUT);
            expect((await queryResponse).status()).toBe(200);

            // * Verify the end is the last millisecond of the minute the dialog opened in, so the
            // range stops there instead of running on, and the start is an hour before that minute.
            // The minute can tick over while the dialog opens, so either side of it is accepted
            const openedMinutes: number[] = [];
            for (let minute = openedAt - (openedAt % MINUTE_MS); minute <= appliedAt; minute += MINUTE_MS) {
                openedMinutes.push(minute);
            }
            const minuteEnds = openedMinutes.map((minute) => formatFilterDate(minute + MINUTE_MS - 1));
            expect(minuteEnds).toContain(body.date_to);
            const openedMinute = openedMinutes[minuteEnds.indexOf(body.date_to)];
            expect(body.date_from).toBe(formatFilterDate(openedMinute - 60 * MINUTE_MS));

            // * Verify the just-written entry is inside the range, which ends with the current minute
            await expect(serverLogs.row(marker)).toBeVisible();

            // * Verify the duration field shows the range rather than a preset
            await expect(serverLogs.durationValue).toHaveValue(/–/);

            // # Clear the range
            await serverLogs.selectDuration('All time');

            // * Verify the duration field is back to all time
            await expect(serverLogs.durationValue).toHaveValue('All time');
        },
    );

    /**
     * @objective Verify a link with filters in its query string opens the viewer with those
     * filters applied, and that the URL keeps following the filters so a reload keeps them.
     */
    test(
        'opens a shared link with its filters applied and keeps them in the URL',
        {tag: ['@system_console', '@server_logs']},
        async ({pw}) => {
            const {adminUser, adminClient} = await pw.initSetup();
            const marker = `pw-log-${pw.random.id()}`;

            // # Write a uniquely identifiable entry to the server log
            await writeServerLogEntry(adminClient, marker);

            // # Log in as admin and wait for the entry to reach the server logs page
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            await systemConsolePage.gotoServerLogs();
            const serverLogs = systemConsolePage.serverLogs;
            await serverLogs.toBeVisible();
            await expect(async () => {
                await serverLogs.reloadButton.click();
                await expect(serverLogs.row(marker)).toBeVisible({timeout: 2000});
            }).toPass({timeout: 30000});

            // # Open a link to the entry's errors in the last hour
            const page = systemConsolePage.page;
            const queryRequest = page.waitForRequest(
                (request) => request.url().includes('/api/v4/logs/query') && request.method() === 'POST',
            );
            await systemConsolePage.gotoServerLogs(`?search=${marker}&levels=error&range=60`);
            await serverLogs.toBeVisible();

            // * Verify the first query asks for the link's filters
            const body = (await queryRequest).postDataJSON();
            expect(body.search).toBe(marker);
            expect(body.log_levels).toEqual(['panic', 'fatal', 'critical', 'error']);
            expect(body.date_from).toMatch(FILTER_DATE_LAYOUT);

            // * Verify the filter row shows them and only the entry is listed
            await expect(serverLogs.searchInput).toHaveValue(marker);
            await expect(serverLogs.levelsValue).toHaveValue('1 selected');
            await expect(serverLogs.durationValue).toHaveValue('Last hour');
            await expect(serverLogs.rows).toHaveCount(1);
            await expect(serverLogs.row(marker)).toBeVisible();

            // # Widen the time range
            await serverLogs.selectDuration('Last 24 hours');

            // * Verify the URL follows the change and keeps the other filters
            await expect
                .poll(() => Object.fromEntries(new URL(page.url()).searchParams))
                .toEqual({
                    search: marker,
                    levels: 'error',
                    node: '',
                    range: '1440',
                });

            // # Reload the page
            await page.reload();
            await serverLogs.toBeVisible();

            // * Verify the filters survive the reload
            await expect(serverLogs.searchInput).toHaveValue(marker);
            await expect(serverLogs.levelsValue).toHaveValue('1 selected');
            await expect(serverLogs.durationValue).toHaveValue('Last 24 hours');
            await expect(serverLogs.row(marker)).toBeVisible();
        },
    );

    /**
     * @objective Verify the selected log format is remembered across a page reload.
     */
    test(
        'keeps the selected log format across a page reload',
        {tag: ['@system_console', '@server_logs']},
        async ({pw}) => {
            const {adminUser} = await pw.initSetup();

            // # Log in as admin and go to the server logs page
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            await systemConsolePage.gotoServerLogs();
            await systemConsolePage.toBeVisible();

            const serverLogs = systemConsolePage.serverLogs;

            // * Verify the structured viewer is shown by default
            await serverLogs.toBeStructuredFormat();

            // # Switch to plain text
            await serverLogs.selectPlainFormat();

            // * Verify the plain text viewer replaces the structured one
            await serverLogs.toBePlainFormat();

            // # Reload the page
            await systemConsolePage.page.reload();
            await systemConsolePage.toBeVisible();

            // * Verify plain text is still selected
            await serverLogs.toBePlainFormat();

            // # Switch back to structured
            await serverLogs.selectStructuredFormat();
            await systemConsolePage.page.reload();
            await systemConsolePage.toBeVisible();

            // * Verify structured is still selected
            await serverLogs.toBeStructuredFormat();
        },
    );
});
