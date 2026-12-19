// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

export const enum Mark {
    ChannelLinkClicked = 'SidebarChannelLink#click',
    GlobalThreadsLinkClicked = 'GlobalThreadsLink#click',
    PostSelected = 'PostList#postSelected',
    TeamLinkClicked = 'TeamLink#click',
}

export const enum Measure {
    ChannelSwitch = 'channel_switch',
    GlobalThreadsLoad = 'global_threads_load',
    PageLoad = 'page_load',
    TTFB = 'TTFB',
    TTLB = 'TTLB',
    SplashScreen = 'splash_screen',
    DomInteractive = 'dom_interactive',
    RhsLoad = 'rhs_load',
    TeamSwitch = 'team_switch',
}

// Cleared once a channel or team switch has been measured, or when a plugin channel view
// replaces the post list that would have measured it. Keeps the next switch from using a stale start.
export function clearChannelSwitchMarks() {
    performance.clearMarks(Mark.ChannelLinkClicked);
    performance.clearMarks(Mark.TeamLinkClicked);
}

export function markAndReport(name: string): PerformanceMark {
    return performance.mark(name, {
        detail: {
            report: true,
        },
    });
}

/**
 * Measures the duration between two performance marks, schedules it to be reported to the server, and returns the
 * PerformanceMeasure created by doing this. If endMark is omitted, the measure will measure the duration until now.
 *
 * If either the start or end mark does not exist, undefined will be returned, and if canFail is false, an error
 * will be logged.
 */
export function measureAndReport({
    name,
    startMark,
    endMark,
    labels,
    canFail = false,
}: {
    name: string;
    startMark: string | DOMHighResTimeStamp;
    endMark?: string | DOMHighResTimeStamp;
    labels?: Record<string, string>;
    canFail?: boolean;
}): PerformanceMeasure | undefined {
    const options: PerformanceMeasureOptions = {
        start: startMark,
        end: endMark,
        detail: {
            labels,
            report: true,
        },
    };

    try {
        return performance.measure(name, options);
    } catch (e) {
        if (!canFail) {
            // eslint-disable-next-line no-console
            console.error('Unable to measure ' + name, e);
        }

        return undefined;
    }
}

/**
 * Like measureAndReport, but ends the measure after the browser paints the next frame, so it includes rendering
 * the content that was just committed. The start mark is read immediately, so callers may clear it right away.
 *
 * Nothing is reported if the start mark does not exist or if the page is hidden before the frame is painted, since
 * the browser doesn't paint hidden pages.
 */
export function measureAndReportOnNextPaint({
    name,
    startMark,
    labels,
}: {
    name: string;
    startMark: string;
    labels?: Record<string, string>;
}) {
    const startMarks = performance.getEntriesByName(startMark, 'mark');
    if (startMarks.length === 0 || document.hidden) {
        return;
    }

    const startTime = startMarks[startMarks.length - 1].startTime;

    let hidden = false;
    const onVisibilityChange = () => {
        hidden = true;
    };
    document.addEventListener('visibilitychange', onVisibilityChange);

    requestAnimationFrame(() => {
        setTimeout(() => {
            document.removeEventListener('visibilitychange', onVisibilityChange);

            if (!hidden) {
                measureAndReport({name, startMark: startTime, labels});
            }
        }, 0);
    });
}
