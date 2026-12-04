// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import type {ComponentProps} from 'react';

import {TimestampFormat} from '@mattermost/types/config';
import type {UserProfile} from '@mattermost/types/users';
import type {DeepPartial} from '@mattermost/types/utilities';

import * as preferencesActions from 'mattermost-redux/actions/preferences';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
import {Preferences} from 'utils/constants';

import type {GlobalState} from 'types/store';

import DateTimeDisplayFormatSetting from './date_time_display_format_setting';

describe('DateTimeDisplayFormatSetting', () => {
    const userId = 'user_id';

    const baseState: DeepPartial<GlobalState> = {
        entities: {
            users: {
                currentUserId: userId,
            },
            general: {
                config: {
                    DateTimeDisplayFormat: TimestampFormat.STANDARD,
                    ShowTimestampSeconds: 'false',
                },
            },
            preferences: {
                myPreferences: {},
                userPreferences: {},
            },
        },
    };

    const baseProps: ComponentProps<typeof DateTimeDisplayFormatSetting> = {
        user: {id: userId} as UserProfile,
        active: true,
        areAllSectionsInactive: false,
        updateSection: jest.fn(),
        configTimestampFormat: TimestampFormat.STANDARD,
        configShowTimestampSeconds: false,
        timestampFormat: TimestampFormat.STANDARD,
        militaryTime: 'false',
        showTimestampSeconds: 'false',
    };

    beforeEach(() => {
        jest.clearAllMocks();
    });

    test('handleSubmit saves format preference when selection differs from system default', async () => {
        const savePreferences = jest.spyOn(preferencesActions, 'savePreferences').mockReturnValue({type: 'MOCK_SAVE'} as never);
        jest.spyOn(preferencesActions, 'deletePreferences').mockReturnValue({type: 'MOCK_DELETE'} as never);
        const updateSection = jest.fn();

        renderWithContext(
            <DateTimeDisplayFormatSetting
                {...baseProps}
                updateSection={updateSection}
            />,
            baseState,
        );

        await userEvent.click(screen.getByLabelText(/Relative \(example: 3 hours ago/i));
        await userEvent.click(screen.getByTestId('saveSetting'));

        expect(savePreferences).toHaveBeenCalledWith(userId, expect.arrayContaining([
            expect.objectContaining({
                category: Preferences.CATEGORY_DISPLAY_SETTINGS,
                name: Preferences.DATETIME_DISPLAY_FORMAT,
                value: TimestampFormat.RELATIVE,
            }),
        ]));
        expect(updateSection).toHaveBeenCalledWith('');
    });

    test('handleSubmit deletes format preference when selection matches system default', async () => {
        const savePreferences = jest.spyOn(preferencesActions, 'savePreferences').mockReturnValue({type: 'MOCK_SAVE'} as never);
        const deletePreferences = jest.spyOn(preferencesActions, 'deletePreferences').mockReturnValue({type: 'MOCK_DELETE'} as never);
        const updateSection = jest.fn();

        const state: DeepPartial<GlobalState> = {
            ...baseState,
            entities: {
                ...baseState.entities,
                preferences: {
                    myPreferences: {
                        [`${Preferences.CATEGORY_DISPLAY_SETTINGS}--${Preferences.DATETIME_DISPLAY_FORMAT}`]: {
                            user_id: userId,
                            category: Preferences.CATEGORY_DISPLAY_SETTINGS,
                            name: Preferences.DATETIME_DISPLAY_FORMAT,
                            value: TimestampFormat.RELATIVE,
                        },
                    },
                    userPreferences: {},
                },
            },
        };

        renderWithContext(
            <DateTimeDisplayFormatSetting
                {...baseProps}
                updateSection={updateSection}
            />,
            state,
        );

        await userEvent.click(screen.getByLabelText(/Standard \(example: 4:32 PM\)/i));
        await userEvent.click(screen.getByTestId('saveSetting'));

        expect(deletePreferences).toHaveBeenCalledWith(userId, expect.arrayContaining([
            expect.objectContaining({
                category: Preferences.CATEGORY_DISPLAY_SETTINGS,
                name: Preferences.DATETIME_DISPLAY_FORMAT,
                value: TimestampFormat.STANDARD,
            }),
        ]));
        expect(savePreferences).not.toHaveBeenCalled();
        expect(updateSection).toHaveBeenCalledWith('');
    });

    test('updates timestamp format examples for 24-hour clock selection', async () => {
        const updateSection = jest.fn();

        renderWithContext(
            <DateTimeDisplayFormatSetting
                {...baseProps}
                updateSection={updateSection}
            />,
            baseState,
        );

        await userEvent.click(screen.getByLabelText(/24-hour clock \(example: 16:00\)/i));

        expect(screen.getByLabelText(/Standard \(example: 16:32\)/i)).toBeInTheDocument();
        expect(screen.getByLabelText(/Date and Time \(example: Jun 1, 16:32\)/i)).toBeInTheDocument();
        expect(screen.getByLabelText(/Show seconds in timestamps \(example: 16:32\)/i)).toBeInTheDocument();
    });

    test('handleUpdateSection without section resets unsaved clock and format selections', async () => {
        const updateSection = jest.fn();

        renderWithContext(
            <DateTimeDisplayFormatSetting
                {...baseProps}
                updateSection={updateSection}
            />,
            baseState,
        );

        await userEvent.click(screen.getByLabelText(/24-hour clock \(example: 16:00\)/i));
        await userEvent.click(screen.getByLabelText(/Show seconds in timestamps/i));
        await userEvent.click(screen.getByLabelText(/Relative \(example: 3 hours ago/i));

        expect(screen.queryByLabelText(/Show seconds in timestamps/i)).not.toBeInTheDocument();

        await userEvent.click(screen.getByTestId('cancelButton'));

        expect(screen.getByLabelText(/12-hour clock \(example: 4:00 PM\)/i)).toBeChecked();
        expect(screen.getByLabelText(/24-hour clock \(example: 16:00\)/i)).not.toBeChecked();
        expect(screen.getByLabelText(/Standard \(example: 4:32 PM\)/i)).toBeChecked();
        expect(screen.getByLabelText(/Relative \(example: 3 hours ago/i)).not.toBeChecked();
        expect(screen.getByLabelText(/Show seconds in timestamps/i)).not.toBeChecked();
        expect(updateSection).toHaveBeenCalledWith('');
    });

    test('hides show seconds setting when relative format is selected', async () => {
        renderWithContext(
            <DateTimeDisplayFormatSetting
                {...baseProps}
            />,
            baseState,
        );

        expect(screen.getByLabelText(/Show seconds in timestamps/i)).toBeInTheDocument();

        await userEvent.click(screen.getByLabelText(/Relative \(example: 3 hours ago/i));

        expect(screen.queryByLabelText(/Show seconds in timestamps/i)).not.toBeInTheDocument();
    });

    test('handleSubmit deletes seconds preference when selection matches system default from config', async () => {
        const savePreferences = jest.spyOn(preferencesActions, 'savePreferences').mockReturnValue({type: 'MOCK_SAVE'} as never);
        const deletePreferences = jest.spyOn(preferencesActions, 'deletePreferences').mockReturnValue({type: 'MOCK_DELETE'} as never);
        const updateSection = jest.fn();

        const state: DeepPartial<GlobalState> = {
            ...baseState,
            entities: {
                ...baseState.entities,
                general: {
                    config: {
                        DateTimeDisplayFormat: TimestampFormat.STANDARD,
                        ShowTimestampSeconds: 'true',
                    },
                },
            },
        };

        renderWithContext(
            <DateTimeDisplayFormatSetting
                {...baseProps}
                configShowTimestampSeconds={true}
                showTimestampSeconds='true'
                updateSection={updateSection}
            />,
            state,
        );

        await userEvent.click(screen.getByTestId('saveSetting'));

        expect(deletePreferences).toHaveBeenCalledWith(userId, expect.arrayContaining([
            expect.objectContaining({
                category: Preferences.CATEGORY_DISPLAY_SETTINGS,
                name: Preferences.SHOW_TIMESTAMP_SECONDS,
                value: 'true',
            }),
        ]));
        expect(savePreferences).not.toHaveBeenCalledWith(userId, expect.arrayContaining([
            expect.objectContaining({
                name: Preferences.SHOW_TIMESTAMP_SECONDS,
            }),
        ]));
        expect(updateSection).toHaveBeenCalledWith('');
    });

    test('handleSubmit saves seconds preference when selection differs from system default from config', async () => {
        const savePreferences = jest.spyOn(preferencesActions, 'savePreferences').mockReturnValue({type: 'MOCK_SAVE'} as never);
        jest.spyOn(preferencesActions, 'deletePreferences').mockReturnValue({type: 'MOCK_DELETE'} as never);
        const updateSection = jest.fn();

        const state: DeepPartial<GlobalState> = {
            ...baseState,
            entities: {
                ...baseState.entities,
                general: {
                    config: {
                        DateTimeDisplayFormat: TimestampFormat.STANDARD,
                        ShowTimestampSeconds: 'true',
                    },
                },
            },
        };

        renderWithContext(
            <DateTimeDisplayFormatSetting
                {...baseProps}
                configShowTimestampSeconds={true}
                showTimestampSeconds='true'
                updateSection={updateSection}
            />,
            state,
        );

        await userEvent.click(screen.getByLabelText(/Show seconds in timestamps/i));
        await userEvent.click(screen.getByTestId('saveSetting'));

        expect(savePreferences).toHaveBeenCalledWith(userId, expect.arrayContaining([
            expect.objectContaining({
                category: Preferences.CATEGORY_DISPLAY_SETTINGS,
                name: Preferences.SHOW_TIMESTAMP_SECONDS,
                value: 'false',
            }),
        ]));
        expect(updateSection).toHaveBeenCalledWith('');
    });

    test('saving while relative is selected preserves a stored seconds preference', async () => {
        const savePreferences = jest.spyOn(preferencesActions, 'savePreferences').mockReturnValue({type: 'MOCK_SAVE'} as never);
        jest.spyOn(preferencesActions, 'deletePreferences').mockReturnValue({type: 'MOCK_DELETE'} as never);

        renderWithContext(
            <DateTimeDisplayFormatSetting
                {...baseProps}
                timestampFormat={TimestampFormat.RELATIVE}
                showTimestampSeconds='true'
            />,
            baseState,
        );

        expect(screen.queryByLabelText(/Show seconds in timestamps/i)).not.toBeInTheDocument();

        await userEvent.click(screen.getByTestId('saveSetting'));

        expect(savePreferences).toHaveBeenCalledWith(userId, expect.arrayContaining([
            expect.objectContaining({
                name: Preferences.SHOW_TIMESTAMP_SECONDS,
                value: 'true',
            }),
        ]));
    });

    test('saves preferences for the target user rather than the current user', async () => {
        const savePreferences = jest.spyOn(preferencesActions, 'savePreferences').mockReturnValue({type: 'MOCK_SAVE'} as never);
        jest.spyOn(preferencesActions, 'deletePreferences').mockReturnValue({type: 'MOCK_DELETE'} as never);

        renderWithContext(
            <DateTimeDisplayFormatSetting
                {...baseProps}
                user={{id: 'target_user_id'} as UserProfile}
            />,
            baseState,
        );

        await userEvent.click(screen.getByLabelText(/Relative \(example: 3 hours ago/i));
        await userEvent.click(screen.getByTestId('saveSetting'));

        expect(savePreferences).toHaveBeenCalledWith('target_user_id', expect.any(Array));
    });

    test('pressing Enter saves the current selections, not the ones from when the section opened', async () => {
        const savePreferences = jest.spyOn(preferencesActions, 'savePreferences').mockReturnValue({type: 'MOCK_SAVE'} as never);
        jest.spyOn(preferencesActions, 'deletePreferences').mockReturnValue({type: 'MOCK_DELETE'} as never);
        const updateSection = jest.fn();

        renderWithContext(
            <DateTimeDisplayFormatSetting
                {...baseProps}
                updateSection={updateSection}
            />,
            baseState,
        );

        await userEvent.click(screen.getByLabelText(/24-hour clock \(example: 16:00\)/i));
        await userEvent.click(screen.getByLabelText(/Date and Time \(example/i));
        await userEvent.keyboard('{Enter}');

        expect(savePreferences).toHaveBeenCalledWith(userId, expect.arrayContaining([
            expect.objectContaining({name: Preferences.USE_MILITARY_TIME, value: 'true'}),
            expect.objectContaining({name: Preferences.DATETIME_DISPLAY_FORMAT, value: TimestampFormat.DATE_AND_TIME}),
        ]));
        expect(updateSection).toHaveBeenCalledWith('');
    });

    test('discards unsaved selections when the section is closed and opened again', async () => {
        const {rerender} = renderWithContext(
            <DateTimeDisplayFormatSetting {...baseProps}/>,
            baseState,
        );

        await userEvent.click(screen.getByLabelText(/24-hour clock \(example: 16:00\)/i));
        await userEvent.click(screen.getByLabelText(/Relative \(example: 3 hours ago/i));
        expect(screen.getByLabelText(/24-hour clock \(example: 16:00\)/i)).toBeChecked();

        // Another Display section is opened without saving, then this one is opened again
        rerender(
            <DateTimeDisplayFormatSetting
                {...baseProps}
                active={false}
            />,
        );
        rerender(
            <DateTimeDisplayFormatSetting
                {...baseProps}
                active={true}
            />,
        );

        expect(screen.getByLabelText(/12-hour clock \(example: 4:00 PM\)/i)).toBeChecked();
        expect(screen.getByLabelText(/Standard \(example: 4:32 PM\)/i)).toBeChecked();
        expect(screen.getByLabelText(/Show seconds in timestamps/i)).toBeInTheDocument();
    });
});
