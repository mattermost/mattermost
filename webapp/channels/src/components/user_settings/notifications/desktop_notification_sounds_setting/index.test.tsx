// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import type {Props} from './index';
import DesktopNotificationSoundsSettings from './index';

jest.mock('utils/notification_sounds', () => ({
    ...jest.requireActual('utils/notification_sounds'),
    tryNotificationSound: jest.fn(),
    tryNotificationRing: jest.fn(),
    stopTryNotificationRing: jest.fn(),
}));

describe('DesktopNotificationSoundsSettings', () => {
    const baseProps: Props = {
        active: true,
        updateSection: jest.fn(),
        onSubmit: jest.fn(),
        onCancel: jest.fn(),
        saving: false,
        error: '',
        setParentState: jest.fn(),
        areAllSectionsInactive: false,
        desktopSound: 'true',
        desktopNotificationSound: 'Bing',
        isCallsRingingEnabled: true,
        callsDesktopSound: 'true',
        callsNotificationSound: 'Calm',
    };

    test('should name each sound dropdown with its checkbox label', () => {
        renderWithContext(<DesktopNotificationSoundsSettings {...baseProps}/>);

        expect(screen.getByRole('combobox', {name: 'Message notification sound'})).toBeInTheDocument();
        expect(screen.getByRole('combobox', {name: 'Incoming call sound'})).toBeInTheDocument();
    });

    test('should change the incoming call sound with the keyboard', async () => {
        const setParentState = jest.fn();
        renderWithContext(
            <DesktopNotificationSoundsSettings
                {...baseProps}
                setParentState={setParentState}
            />,
        );

        screen.getByRole('combobox', {name: 'Incoming call sound'}).focus();
        await userEvent.keyboard('{ArrowDown}');
        expect(screen.getByRole('listbox')).toBeInTheDocument();

        await userEvent.keyboard('{ArrowDown}{Enter}');

        expect(setParentState).toHaveBeenCalledWith('callsNotificationSound', 'Urgent');
    });
});
