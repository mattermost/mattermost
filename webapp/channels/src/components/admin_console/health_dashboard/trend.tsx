// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useState} from 'react';
import {defineMessages, FormattedMessage, useIntl} from 'react-intl';
import type {IntlShape} from 'react-intl';

import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {HealthFinding} from '@mattermost/types/health';

import {isHealthFindingNodeLeft} from 'mattermost-redux/utils/health_utils';

import RelativeTime, {ExactTime} from './relative_time';

const durationMessages = defineMessages({
    days: {id: 'admin.health_dashboard.duration.whole_days', defaultMessage: '{days, plural, one {# day} other {# days}}'},
    hours: {id: 'admin.health_dashboard.duration.whole_hours', defaultMessage: '{hours, plural, one {# hour} other {# hours}}'},
    minutes: {id: 'admin.health_dashboard.duration.whole_minutes', defaultMessage: '{minutes, plural, one {# minute} other {# minutes}}'},
});

const sinceMessages = defineMessages({
    firing: {id: 'admin.health_dashboard.trend.firing_since', defaultMessage: 'Open since {time}'},
    unknown: {id: 'admin.health_dashboard.trend.unknown_since', defaultMessage: "Couldn't run since {time}"},
});

const MINUTE = 60 * 1000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

// One rounded unit, such as "22 hours", never shorter than a minute. The breakpoints match
// RelativeTime's, so a duration and a relative time on the page round the same way.
export function formatDuration(ms: number, formatMessage: IntlShape['formatMessage']) {
    if (ms < 59.5 * MINUTE) {
        return formatMessage(durationMessages.minutes, {minutes: Math.max(Math.round(ms / MINUTE), 1)});
    }
    if (ms < 23.5 * HOUR) {
        return formatMessage(durationMessages.hours, {hours: Math.round(ms / HOUR)});
    }
    return formatMessage(durationMessages.days, {days: Math.round(ms / DAY)});
}

// As often as the shown unit can change, like RelativeTime's refresh intervals.
function refreshInterval(elapsed: number) {
    if (elapsed < HOUR) {
        return 15 * 1000;
    }
    if (elapsed < DAY) {
        return 5 * MINUTE;
    }
    return HOUR;
}

type Props = {
    finding: HealthFinding;

    // When the findings were loaded. Durations never count from earlier than it, even if the
    // browser clock is set back.
    now: number;
};

const Trend = ({finding, now}: Props) => {
    const {formatMessage} = useIntl();

    // Starts from the current time, because switching tabs or grouping mounts the row again.
    const [ticked, setTicked] = useState(Date.now);
    const elapsed = Math.max(now, ticked) - finding.state_since;
    const counting = finding.state !== 'resolved';

    // Re-armed on every tick, not only when elapsed changes: a clock set back leaves elapsed as it was.
    useEffect(() => {
        if (!counting) {
            return undefined;
        }
        const timer = setTimeout(() => setTicked(Date.now()), refreshInterval(elapsed));
        return () => clearTimeout(timer);
    }, [counting, elapsed, ticked]);

    if (isHealthFindingNodeLeft(finding)) {
        return (
            <FormattedMessage
                id='admin.health_dashboard.trend.node_left'
                defaultMessage='Last seen {time}'
                values={{time: <RelativeTime value={finding.last_seen_at}/>}}
            />
        );
    }

    if (!counting) {
        return (
            <FormattedMessage
                id='admin.health_dashboard.trend.resolved'
                defaultMessage='Resolved {time}'
                values={{time: <RelativeTime value={finding.state_since}/>}}
            />
        );
    }

    const duration = formatDuration(elapsed, formatMessage);
    const unknown = finding.state === 'unknown';
    return (
        <WithTooltip
            title={(
                <FormattedMessage
                    {...(unknown ? sinceMessages.unknown : sinceMessages.firing)}
                    values={{time: <ExactTime value={finding.state_since}/>}}
                />
            )}
        >
            <span>
                {unknown ? (
                    <FormattedMessage
                        id='admin.health_dashboard.trend.unknown'
                        defaultMessage="Couldn't run for {duration}"
                        values={{duration}}
                    />
                ) : (
                    <FormattedMessage
                        id='admin.health_dashboard.trend.firing'
                        defaultMessage='Open for {duration}'
                        values={{duration}}
                    />
                )}
            </span>
        </WithTooltip>
    );
};

export default Trend;
