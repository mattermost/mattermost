// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage} from 'react-intl';

import {WithTooltip} from '@mattermost/shared/components/tooltip';

import Timestamp from 'components/timestamp';
import type {Props as TimestampProps} from 'components/timestamp/timestamp';

// One rounded unit of minutes, hours or days, with the same breakpoints as formatDuration. Days
// count elapsed time rather than calendar days, so there is no "yesterday".
const UNITS: TimestampProps['units'] = [
    {
        within: ['second', -45],
        display: (
            <FormattedMessage
                id='admin.health_dashboard.just_now'
                defaultMessage='just now'
            />
        ),
        updateIntervalInSeconds: 15,
    },
    {within: ['minute', -59.5], display: ['minute']},
    {within: ['hour', -23.5], display: ['hour']},
    {within: ['day', -Infinity, false], display: ['day', 1, false], updateIntervalInSeconds: 60 * 60},
];

// Such as "Monday, December 21, 2026 at 9:30:15 AM CET", in the viewer's timezone and clock format.
export const exactDateFormat: TimestampProps['useDate'] = {
    weekday: 'long',
    day: 'numeric',
    month: 'long',
    year: 'numeric',
};

export const exactTimeFormat: TimestampProps['useTime'] = {
    hour: 'numeric',
    minute: 'numeric',
    second: 'numeric',
    timeZoneName: 'short',
};

export const ExactTime = ({value, useSemanticOutput = false}: {value: number; useSemanticOutput?: boolean}) => (
    <Timestamp
        value={value}
        useRelative={false}
        useDate={exactDateFormat}
        useTime={exactTimeFormat}
        useSemanticOutput={useSemanticOutput}
    />
);

type Props = {
    value: number;

    // Opens the tooltip on focus too. Times inside a finding row are not focusable, as the row's
    // expanded detail lists them instead.
    focusable?: boolean;
};

// Times come from the server, so a browser clock that runs behind sees them in the future, which
// no unit above matches and Timestamp would render as an empty string.
const RelativeTime = ({value, focusable = false}: Props) => (
    <WithTooltip title={<ExactTime value={value}/>}>
        {/* eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- WithTooltip's useFocus only fires on its cloned child, so the exact time is otherwise mouse-only */}
        <span tabIndex={focusable ? 0 : undefined}>
            <Timestamp
                value={Math.min(value, Date.now())}
                units={UNITS}
                numeric='always'
                useDate={false}
                useTime={false}
            />
        </span>
    </WithTooltip>
);

export default RelativeTime;
