// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useRef, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useDispatch} from 'react-redux';

import {TimestampFormat} from '@mattermost/types/config';
import type {PreferenceType} from '@mattermost/types/preferences';
import type {UserProfile} from '@mattermost/types/users';

import {deletePreferences, savePreferences} from 'mattermost-redux/actions/preferences';

import SettingItemMax from 'components/setting_item_max';
import SettingItemMin from 'components/setting_item_min';
import type SettingItemMinComponent from 'components/setting_item_min';

import {Preferences} from 'utils/constants';
import {getTimestampFormatLabel, getTimestampFormatShortLabel, getTimestampFormatTimeExample, supportsTimestampSeconds} from 'utils/datetime_display_format';

import './date_time_display_format_setting.scss';

type Props = {
    user: UserProfile;
    active: boolean;
    areAllSectionsInactive: boolean;
    updateSection: (section?: string) => void;
    configTimestampFormat: TimestampFormat;
    configShowTimestampSeconds: boolean;
    timestampFormat: TimestampFormat;
    militaryTime: string;

    // The stored show-seconds setting. Unlike what is displayed, it is not forced off for Relative,
    // so that saving while Relative is selected does not wipe the seconds preference.
    showTimestampSeconds: string;
};

export const DATE_AND_TIME_SECTION = 'date_and_time';

const FORMAT_OPTIONS = [
    TimestampFormat.STANDARD,
    TimestampFormat.RELATIVE,
    TimestampFormat.DATE_AND_TIME,
];

export function isDateAndTimeSectionActive(activeSection: string): boolean {
    return activeSection === DATE_AND_TIME_SECTION ||
        activeSection === 'clock' ||
        activeSection === Preferences.DATETIME_DISPLAY_FORMAT;
}

function getClockDisplayShortLabel(militaryTime: string, intl: ReturnType<typeof useIntl>) {
    if (militaryTime === 'true') {
        return intl.formatMessage({
            id: 'user.settings.display.militaryClockShort',
            defaultMessage: '24-hour clock',
        });
    }

    return intl.formatMessage({
        id: 'user.settings.display.normalClockShort',
        defaultMessage: '12-hour clock',
    });
}

export default function DateTimeDisplayFormatSetting({
    user,
    active,
    areAllSectionsInactive,
    updateSection,
    configTimestampFormat,
    configShowTimestampSeconds,
    timestampFormat,
    militaryTime,
    showTimestampSeconds,
}: Props) {
    const intl = useIntl();
    const dispatch = useDispatch();
    const userId = user.id;
    const configFormat = configTimestampFormat;
    const configSeconds = configShowTimestampSeconds;
    const effectiveFormat = timestampFormat;
    const effectiveShowSeconds = effectiveFormat !== TimestampFormat.RELATIVE && showTimestampSeconds === 'true';
    const effectiveMilitaryTime = militaryTime === 'true';

    const [formatSelection, setFormatSelection] = useState(effectiveFormat);
    const [clockSelection, setClockSelection] = useState(militaryTime);
    const [secondsSelection, setSecondsSelection] = useState(showTimestampSeconds);
    const minRef = useRef<SettingItemMinComponent>(null);
    const prevActiveRef = useRef(active);

    useEffect(() => {
        if (prevActiveRef.current && !active && areAllSectionsInactive) {
            minRef.current?.focus();
        }
        prevActiveRef.current = active;
    }, [active, areAllSectionsInactive]);

    // Start every edit from what is saved. This component stays mounted while another section is open, so
    // unsaved choices would otherwise come back, and be saved, when the section is opened again. The
    // selections are also reset when the saved values change, for example after saving.
    const [prevActive, setPrevActive] = useState(active);
    const [prevSaved, setPrevSaved] = useState({format: effectiveFormat, clock: militaryTime, seconds: showTimestampSeconds});
    const reopened = active && !prevActive;
    const savedChanged = prevSaved.format !== effectiveFormat || prevSaved.clock !== militaryTime || prevSaved.seconds !== showTimestampSeconds;
    if (active !== prevActive || savedChanged) {
        setPrevActive(active);
        setPrevSaved({format: effectiveFormat, clock: militaryTime, seconds: showTimestampSeconds});
        if (reopened || savedChanged) {
            setFormatSelection(effectiveFormat);
            setClockSelection(militaryTime);
            setSecondsSelection(showTimestampSeconds);
        }
    }

    const handleUpdateSection = useCallback((section?: string) => {
        if (!section) {
            setFormatSelection(effectiveFormat);
            setClockSelection(militaryTime);
            setSecondsSelection(showTimestampSeconds);
        }
        updateSection(section);
    }, [effectiveFormat, militaryTime, showTimestampSeconds, updateSection]);

    // SettingItemMax registers its Enter-key handler once on mount, so it keeps calling the first
    // handleSubmit it was given. Read the current selections from a ref so that saving with the
    // keyboard uses what the user chose, the same as clicking Save.
    const latestRef = useRef({userId, clockSelection, secondsSelection, formatSelection, configFormat, configSeconds, updateSection});
    latestRef.current = {userId, clockSelection, secondsSelection, formatSelection, configFormat, configSeconds, updateSection};

    const handleSubmit = useCallback(async () => {
        const {
            userId: targetUserId,
            clockSelection: clock,
            secondsSelection: seconds,
            formatSelection: format,
            configFormat: defaultFormat,
            configSeconds: defaultSeconds,
            updateSection: closeSection,
        } = latestRef.current;

        const preferencesToSave: PreferenceType[] = [];
        const preferencesToDelete: PreferenceType[] = [];

        const clockPreference: PreferenceType = {
            user_id: targetUserId,
            category: Preferences.CATEGORY_DISPLAY_SETTINGS,
            name: Preferences.USE_MILITARY_TIME,
            value: clock,
        };

        const secondsPreference: PreferenceType = {
            user_id: targetUserId,
            category: Preferences.CATEGORY_DISPLAY_SETTINGS,
            name: Preferences.SHOW_TIMESTAMP_SECONDS,
            value: seconds,
        };

        const formatPreference: PreferenceType = {
            user_id: targetUserId,
            category: Preferences.CATEGORY_DISPLAY_SETTINGS,
            name: Preferences.DATETIME_DISPLAY_FORMAT,
            value: format,
        };

        if (clock === Preferences.USE_MILITARY_TIME_DEFAULT) {
            preferencesToDelete.push(clockPreference);
        } else {
            preferencesToSave.push(clockPreference);
        }

        if (seconds === (defaultSeconds ? 'true' : 'false')) {
            preferencesToDelete.push(secondsPreference);
        } else {
            preferencesToSave.push(secondsPreference);
        }

        if (format === defaultFormat) {
            preferencesToDelete.push(formatPreference);
        } else {
            preferencesToSave.push(formatPreference);
        }

        if (preferencesToDelete.length > 0) {
            await dispatch(deletePreferences(targetUserId, preferencesToDelete));
        }

        if (preferencesToSave.length > 0) {
            await dispatch(savePreferences(targetUserId, preferencesToSave));
        }

        closeSection('');
    }, [dispatch]);

    const summary = intl.formatMessage({
        id: 'user.settings.display.dateAndTimeSummary',
        defaultMessage: '{clock}{secondsPrefix}{formatPrefix}',
    }, {
        clock: getClockDisplayShortLabel(effectiveMilitaryTime ? 'true' : 'false', intl),
        secondsPrefix: effectiveShowSeconds ? intl.formatMessage({
            id: 'user.settings.display.dateAndTimeSummarySeconds',
            defaultMessage: ', with seconds',
        }) : '',
        formatPrefix: intl.formatMessage({
            id: 'user.settings.display.dateAndTimeSummaryFormat',
            defaultMessage: ' · {format}',
        }, {
            format: getTimestampFormatShortLabel(effectiveFormat, intl),
        }),
    });

    const labelOptions = {
        useMilitaryTime: clockSelection === 'true',
        showTimestampSeconds: secondsSelection === 'true',
    };
    const showSecondsSetting = supportsTimestampSeconds(formatSelection);

    if (active) {
        return (
            <SettingItemMax
                title={
                    <FormattedMessage
                        id='user.settings.display.dateAndTimeTitle'
                        defaultMessage='Date and Time'
                    />
                }
                inputs={[
                    <fieldset key='clockDisplaySetting'>
                        <legend className='form-legend'>
                            <FormattedMessage
                                id='user.settings.display.clockDisplay'
                                defaultMessage='Clock Display'
                            />
                        </legend>
                        <div className='radio'>
                            <label>
                                <input
                                    id='dateAndTimeClockFormatA'
                                    type='radio'
                                    name='dateAndTimeClockFormat'
                                    checked={clockSelection === 'false'}
                                    onChange={() => setClockSelection('false')}
                                />
                                <FormattedMessage
                                    id='user.settings.display.normalClock'
                                    defaultMessage='12-hour clock (example: 4:00 PM)'
                                />
                            </label>
                            <br/>
                        </div>
                        <div className='radio'>
                            <label>
                                <input
                                    id='dateAndTimeClockFormatB'
                                    type='radio'
                                    name='dateAndTimeClockFormat'
                                    checked={clockSelection === 'true'}
                                    onChange={() => setClockSelection('true')}
                                />
                                <FormattedMessage
                                    id='user.settings.display.militaryClock'
                                    defaultMessage='24-hour clock (example: 16:00)'
                                />
                            </label>
                            <br/>
                        </div>
                    </fieldset>,
                    <React.Fragment key='timestampFormatSetting'>
                        <hr/>
                        <fieldset className='timestamp-format-setting'>
                            <legend className='form-legend'>
                                <FormattedMessage
                                    id='user.settings.display.timestampFormatTitle'
                                    defaultMessage='Timestamp Format'
                                />
                            </legend>
                            <div className='timestamp-format-options'>
                                {FORMAT_OPTIONS.map((format) => (
                                    <div
                                        className='radio'
                                        key={format}
                                    >
                                        <label>
                                            <input
                                                id={`timestampFormat-${format}`}
                                                type='radio'
                                                name='timestampFormat'
                                                checked={formatSelection === format}
                                                onChange={() => setFormatSelection(format)}
                                            />
                                            {getTimestampFormatLabel(format, intl, labelOptions)}
                                        </label>
                                        <br/>
                                    </div>
                                ))}
                            </div>
                            {showSecondsSetting && (
                                <div className='checkbox'>
                                    <label>
                                        <input
                                            id='dateAndTimeShowSeconds'
                                            type='checkbox'
                                            checked={secondsSelection === 'true'}
                                            onChange={() => setSecondsSelection(secondsSelection === 'true' ? 'false' : 'true')}
                                        />
                                        <FormattedMessage
                                            id='user.settings.display.showTimestampSeconds'
                                            defaultMessage='Show seconds in timestamps (example: {timeExample})'
                                            values={{
                                                timeExample: getTimestampFormatTimeExample(labelOptions),
                                            }}
                                        />
                                    </label>
                                </div>
                            )}
                        </fieldset>
                    </React.Fragment>,
                ]}
                submit={handleSubmit}
                updateSection={handleUpdateSection}
            />
        );
    }

    return (
        <div>
            <SettingItemMin
                ref={minRef}
                title={
                    <FormattedMessage
                        id='user.settings.display.dateAndTimeTitle'
                        defaultMessage='Date and Time'
                    />
                }
                describe={summary}
                section={DATE_AND_TIME_SECTION}
                updateSection={handleUpdateSection}
            />
            <div className='divider-dark'/>
        </div>
    );
}
