// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {UserProfile} from '@mattermost/types/users';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import ManageTimezones from './manage_timezones';

jest.mock('utils/timezone', () => ({
    getBrowserTimezone: jest.fn(() => 'America/New_York'),
}));

describe('components/user_settings/display/manage_timezones/manage_timezones', () => {
    const user = {
        id: 'user_id',
    };

    const requiredProps = {
        user: user as UserProfile,
        locale: '',
        useAutomaticTimezone: true,
        automaticTimezone: '',
        manualTimezone: '',
        timezoneLabel: '',
        timezones: [],
        updateSection: jest.fn(),
        actions: {
            updateMe: jest.fn(() => Promise.resolve({})),
            patchUser: jest.fn(() => Promise.resolve({})),
        },
    };

    test('should name the timezone dropdown', () => {
        renderWithContext(
            <ManageTimezones
                {...requiredProps}
                useAutomaticTimezone={false}
            />,
        );

        expect(screen.getByRole('combobox', {name: 'Timezone'})).toBeInTheDocument();
    });

    test('submitUser() should have called [updateMe, updateSection]', async () => {
        const updateMe = jest.fn(() => Promise.resolve({data: true}));
        const updateSection = jest.fn();
        const props = {
            ...requiredProps,
            updateSection,
            useAutomaticTimezone: false,
            automaticTimezone: 'Europe/London',
            manualTimezone: 'Europe/London',
            timezones: [{
                value: 'GMT Standard Time',
                abbr: 'GMT',
                offset: 0,
                isdst: false,
                text: '(UTC) London',
                utc: ['Europe/London'],
            }],
            actions: {...requiredProps.actions, updateMe},
        };
        renderWithContext(<ManageTimezones {...props}/>);

        // Toggle the automatic timezone checkbox to create a state diff
        await userEvent.click(screen.getByRole('checkbox', {name: /automatic/i}));

        // Click Save to trigger changeTimezone → submitUser
        await userEvent.click(screen.getByTestId('saveSetting'));

        const expected = {
            ...props.user,
            timezone: {
                useAutomaticTimezone: 'true',
                manualTimezone: 'Europe/London',
                automaticTimezone: 'America/New_York',
            },
        };

        expect(updateMe).toHaveBeenCalled();
        expect(updateMe).toHaveBeenCalledWith(expected);

        expect(updateSection).toHaveBeenCalled();
        expect(updateSection).toHaveBeenCalledWith('');
    });

    test('does not overwrite a detected automatic timezone when saving without edits', async () => {
        const updateMe = jest.fn(() => Promise.resolve({data: true}));
        const updateSection = jest.fn();
        const detectedTimezone = 'America/New_York';
        const detectedTimezoneLabel = '(UTC-05:00) Eastern Time (US & Canada)';
        const props = {
            ...requiredProps,
            updateSection,
            useAutomaticTimezone: true,
            automaticTimezone: '',
            manualTimezone: '',
            timezoneLabel: '',
            timezones: [{
                value: 'Eastern Standard Time',
                abbr: 'EST',
                offset: -5,
                isdst: false,
                text: detectedTimezoneLabel,
                utc: [detectedTimezone],
            }],
            actions: {...requiredProps.actions, updateMe},
        };
        const {rerender} = renderWithContext(<ManageTimezones {...props}/>);

        rerender(
            <ManageTimezones
                {...props}
                automaticTimezone={detectedTimezone}
                timezoneLabel={detectedTimezoneLabel}
            />,
        );

        expect(screen.getByText(detectedTimezoneLabel)).toBeVisible();

        await userEvent.click(screen.getByTestId('saveSetting'));

        expect(updateMe).not.toHaveBeenCalled();
        expect(updateSection).toHaveBeenCalledWith('');
    });

    test('preserves a manual timezone edit when automatic timezone detection completes', async () => {
        const updateMe = jest.fn(() => Promise.resolve({data: true}));
        const detectedTimezone = 'America/New_York';
        const detectedTimezoneLabel = '(UTC-05:00) Eastern Time (US & Canada)';
        const manualTimezone = 'Europe/London';
        const manualTimezoneLabel = '(UTC) London';
        const props = {
            ...requiredProps,
            useAutomaticTimezone: true,
            automaticTimezone: '',
            manualTimezone: '',
            timezoneLabel: '',
            timezones: [
                {
                    value: 'Eastern Standard Time',
                    abbr: 'EST',
                    offset: -5,
                    isdst: false,
                    text: detectedTimezoneLabel,
                    utc: [detectedTimezone],
                },
                {
                    value: 'GMT Standard Time',
                    abbr: 'GMT',
                    offset: 0,
                    isdst: false,
                    text: manualTimezoneLabel,
                    utc: [manualTimezone],
                },
            ],
            actions: {...requiredProps.actions, updateMe},
        };
        const {rerender} = renderWithContext(<ManageTimezones {...props}/>);

        await userEvent.click(screen.getByRole('checkbox', {name: /automatic/i}));
        await userEvent.click(screen.getByRole('combobox', {name: 'Timezone'}));
        await userEvent.click(screen.getByText(manualTimezoneLabel));

        rerender(
            <ManageTimezones
                {...props}
                automaticTimezone={detectedTimezone}
                timezoneLabel={detectedTimezoneLabel}
            />,
        );

        expect(screen.getByText(manualTimezoneLabel)).toBeVisible();

        await userEvent.click(screen.getByTestId('saveSetting'));

        expect(updateMe).toHaveBeenCalledWith({
            ...props.user,
            timezone: {
                useAutomaticTimezone: 'false',
                automaticTimezone: detectedTimezone,
                manualTimezone,
            },
        });
    });

    test('keeps the local automatic timezone when the saved manual label changes', async () => {
        const browserTimezone = 'America/New_York';
        const browserTimezoneLabel = '(UTC-05:00) Eastern Time (US & Canada)';
        const savedManualTimezone = 'Europe/London';
        const updatedManualTimezone = 'Asia/Hong_Kong';
        const updatedManualTimezoneLabel = '(UTC+08:00) Hong Kong';
        const props = {
            ...requiredProps,
            useAutomaticTimezone: false,
            automaticTimezone: '',
            manualTimezone: savedManualTimezone,
            timezoneLabel: '(UTC) London',
            timezones: [
                {
                    value: 'Eastern Standard Time',
                    abbr: 'EST',
                    offset: -5,
                    isdst: false,
                    text: browserTimezoneLabel,
                    utc: [browserTimezone],
                },
                {
                    value: 'GMT Standard Time',
                    abbr: 'GMT',
                    offset: 0,
                    isdst: false,
                    text: '(UTC) London',
                    utc: [savedManualTimezone],
                },
                {
                    value: 'Hong Kong Standard Time',
                    abbr: 'HKT',
                    offset: 8,
                    isdst: false,
                    text: updatedManualTimezoneLabel,
                    utc: [updatedManualTimezone],
                },
            ],
        };
        const {rerender} = renderWithContext(<ManageTimezones {...props}/>);

        await userEvent.click(screen.getByRole('checkbox', {name: /automatic/i}));
        expect(screen.getByText(browserTimezoneLabel)).toBeVisible();

        rerender(
            <ManageTimezones
                {...props}
                manualTimezone={updatedManualTimezone}
                timezoneLabel={updatedManualTimezoneLabel}
            />,
        );

        expect(screen.getByText(browserTimezoneLabel)).toBeVisible();
        expect(screen.queryByText(updatedManualTimezoneLabel)).not.toBeInTheDocument();
    });
});
