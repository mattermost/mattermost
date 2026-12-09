// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import moment from 'moment';
import type {Moment} from 'moment-timezone';
import React, {useCallback, useEffect, useMemo, useRef, useState} from 'react';
import {FormattedMessage, defineMessages, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {SchedulingInfo} from '@mattermost/types/schedule_post';

import {savePreferences} from 'mattermost-redux/actions/preferences';
import {testingEnabled} from 'mattermost-redux/selectors/entities/general';
import {isRecurringScheduledPostsEnabled} from 'mattermost-redux/selectors/entities/scheduled_posts';
import {generateCurrentTimezoneLabel, getCurrentTimezone} from 'mattermost-redux/selectors/entities/timezone';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';

import {DMUserTimezone} from 'components/advanced_text_editor/send_button/scheduled_post_custom_time_modal/dm_user_timezone';
import DateTimePickerModal from 'components/date_time_picker_modal/date_time_picker_modal';

import {scheduledPosts} from 'utils/constants';
import type {RepeatDisabledReason} from 'utils/scheduled_post_repeat';

import './scheduled_post_custom_time_modal.scss';

const SCHEDULED_POST_CUSTOM_TIME_INTERVAL = 15; // minutes

const repeatDisabledMessages = defineMessages({
    attachments: {
        id: 'schedule_post.custom_time_modal.repeat_weekly.attachments_tooltip',
        defaultMessage: "Messages with attachments can't repeat",
    },
    burn_on_read: {
        id: 'schedule_post.custom_time_modal.repeat_weekly.burn_on_read_tooltip',
        defaultMessage: "Burn-on-read messages can't repeat",
    },
});

type Props = {
    channelId: string;
    onExited: () => void;
    onConfirm: (schedulingInfo: SchedulingInfo) => Promise<{error?: string}>;
    initialTime?: Moment;
    initialRepeatWeekly?: boolean;

    repeatDisabledReason?: RepeatDisabledReason;
};

export default function ScheduledPostCustomTimeModal({channelId, onExited, onConfirm, initialTime, initialRepeatWeekly = false, repeatDisabledReason}: Props) {
    const allowRecurring = !repeatDisabledReason;
    const {formatMessage} = useIntl();
    const [errorMessage, setErrorMessage] = useState<string>();
    const userTimezone = useSelector(getCurrentTimezone);
    const recurringEnabled = useSelector(isRecurringScheduledPostsEnabled);
    const [repeatWeeklyChecked, setRepeatWeeklyChecked] = useState(initialRepeatWeekly);
    const offerRecurring = recurringEnabled && allowRecurring;

    // While the checkbox can't be offered, keep whatever recurrence the post already has instead
    // of silently clearing it; the job keeps sending existing series while the feature is off.
    const repeatWeekly = offerRecurring ? repeatWeeklyChecked : initialRepeatWeekly;
    const now = moment().tz(userTimezone);
    const currentUserId = useSelector(getCurrentUserId);
    const dispatch = useDispatch();
    const [selectedDateTime, setSelectedDateTime] = useState<Moment>(() => {
        if (initialTime) {
            return initialTime;
        }

        return now.add(1, 'days').set({hour: 9, minute: 0, second: 0, millisecond: 0});
    });

    const userTimezoneLabel = useMemo(() => generateCurrentTimezoneLabel(userTimezone), [userTimezone]);

    const isMounted = useRef(true);
    const isPending = useRef(false);
    const [isConfirming, setIsConfirming] = useState(false);
    useEffect(() => {
        isMounted.current = true;
        return () => {
            isMounted.current = false;
        };
    }, []);

    const handleDateTimeChange = useCallback((dateTime: Moment) => {
        setSelectedDateTime(dateTime);
        setErrorMessage(undefined);
    }, []);

    const handleOnConfirm = useCallback(
        async (dateTime: Moment) => {
            if (isPending.current) {
                return;
            }

            const selectedTime = dateTime.valueOf();
            const schedulingInfo: SchedulingInfo = {
                scheduled_at: selectedTime,
                repeat_type: repeatWeekly ? 'weekly' : '',
                repeat_timezone: repeatWeekly ? userTimezone : '',
            };
            isPending.current = true;
            setIsConfirming(true);
            let response: {error?: string};
            try {
                response = await onConfirm(schedulingInfo);
            } finally {
                // Always release the pending guard, even if onConfirm rejects. Skip the state
                // update if the modal was dismissed while the request was in flight.
                isPending.current = false;
                if (isMounted.current) {
                    setIsConfirming(false);
                }
            }

            dispatch(
                savePreferences(currentUserId, [
                    {
                        user_id: currentUserId,
                        category: scheduledPosts.SCHEDULED_POSTS,
                        name: scheduledPosts.RECENTLY_USED_CUSTOM_TIME,
                        value: JSON.stringify({update_at: moment().tz(userTimezone).valueOf(), timestamp: selectedTime}),
                    },
                ]),
            );

            if (!isMounted.current) {
                return;
            }

            if (response.error) {
                setErrorMessage(response.error);
            } else {
                onExited();
            }
        },
        [onConfirm, onExited, repeatWeekly, userTimezone, dispatch, currentUserId],
    );

    const bodySuffix = useMemo(() => {
        const repeatRow = (
            <div className='ScheduledPostCustomTimeModal__repeat'>
                <input
                    id='scheduled_post_repeat_weekly'
                    type='checkbox'
                    checked={repeatWeekly}
                    disabled={!allowRecurring}
                    onChange={(e) => setRepeatWeeklyChecked(e.target.checked)}
                />
                <label htmlFor='scheduled_post_repeat_weekly'>
                    <FormattedMessage
                        id='schedule_post.custom_time_modal.repeat_weekly'
                        defaultMessage='Repeat weekly'
                    />
                </label>
            </div>
        );

        return (
            <>
                {recurringEnabled && allowRecurring && repeatRow}
                {recurringEnabled && repeatDisabledReason && (
                    <WithTooltip
                        title={formatMessage(repeatDisabledMessages[repeatDisabledReason])}
                        forcedPlacement='bottom-start'
                    >
                        {repeatRow}
                    </WithTooltip>
                )}
                <DMUserTimezone
                    channelId={channelId}
                    selectedTime={selectedDateTime?.toDate()}
                />
            </>
        );
    }, [channelId, selectedDateTime, recurringEnabled, allowRecurring, repeatDisabledReason, repeatWeekly, formatMessage]);

    const label = formatMessage({id: 'schedule_post.custom_time_modal.title', defaultMessage: 'Schedule message'});

    const timePickerInterval = useSelector(testingEnabled) ? 1 : SCHEDULED_POST_CUSTOM_TIME_INTERVAL;

    return (
        <DateTimePickerModal
            className='scheduled_post_custom_time_modal'
            initialTime={selectedDateTime}
            header={
                <FormattedMessage
                    id='schedule_post.custom_time_modal.title'
                    defaultMessage='Schedule message'
                />
            }
            subheading={userTimezoneLabel}
            confirmButtonText={
                <FormattedMessage
                    id='schedule_post.custom_time_modal.confirm_button_text'
                    defaultMessage='Schedule'
                />
            }
            cancelButtonText={
                <FormattedMessage
                    id='schedule_post.custom_time_modal.cancel_button_text'
                    defaultMessage='Cancel'
                />
            }
            ariaLabel={label}
            onExited={onExited}
            onConfirm={handleOnConfirm}
            onChange={handleDateTimeChange}
            bodySuffix={bodySuffix}
            relativeDate={true}
            onCancel={onExited}
            errorText={errorMessage}
            timePickerInterval={timePickerInterval}
            isConfirmDisabled={isConfirming}
            isConfirmLoading={isConfirming}
        />
    );
}
