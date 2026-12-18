// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {Preferences} from 'mattermost-redux/constants';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import LimitVisibleGMsDMs from './limit_visible_gms_dms';

describe('components/user_settings/sidebar/limit_visible_gms_dms', () => {
    const baseProps = {
        userId: 'user_id',
        active: true,
        areAllSectionsInactive: false,
        dmGmLimit: 20,
        updateSection: jest.fn(),
    };

    test('should pick a limit with the keyboard and save it only from Save', async () => {
        const savePreferences = jest.fn(() => Promise.resolve({data: true}));
        renderWithContext(
            <LimitVisibleGMsDMs
                {...baseProps}
                savePreferences={savePreferences}
            />,
        );

        const combobox = screen.getByRole('combobox', {name: 'Number of direct messages to show'});
        combobox.focus();
        await userEvent.keyboard('{ArrowDown}{ArrowDown}{Enter}');

        expect(screen.getByText('40')).toBeInTheDocument();
        expect(savePreferences).not.toHaveBeenCalled();

        await userEvent.click(screen.getByTestId('saveSetting'));

        await waitFor(() => expect(savePreferences).toHaveBeenCalledWith('user_id', [{
            user_id: 'user_id',
            category: Preferences.CATEGORY_SIDEBAR_SETTINGS,
            name: Preferences.LIMIT_VISIBLE_DMS_GMS,
            value: '40',
        }]));
    });
});
