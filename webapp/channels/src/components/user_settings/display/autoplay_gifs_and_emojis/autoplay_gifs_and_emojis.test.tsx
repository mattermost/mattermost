// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {UserProfile} from '@mattermost/types/users';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
import {Preferences} from 'utils/constants';

import AutoplayGifsAndEmojis from './autoplay_gifs_and_emojis';

describe('components/user_settings/display/autoplay_gifs_and_emojis/autoplay_gifs_and_emojis', () => {
    const user = {
        id: 'user_id',
        username: 'username',
    } as UserProfile;

    function getProps(autoplayGifsAndEmojis = 'true') {
        return {
            user,
            autoplayGifsAndEmojis,
            updateSection: jest.fn(),
            actions: {
                savePreferences: jest.fn(),
            },
        };
    }

    test('should show the current value and the description', () => {
        renderWithContext(<AutoplayGifsAndEmojis {...getProps('false')}/>);

        expect(screen.getByRole('radio', {name: 'On'})).not.toBeChecked();
        expect(screen.getByRole('radio', {name: 'Off'})).toBeChecked();
        expect(screen.getByText(/When disabled, they show as still images/)).toBeVisible();
    });

    test('should save the preference when the value changes', async () => {
        const props = getProps('true');
        renderWithContext(<AutoplayGifsAndEmojis {...props}/>);

        await userEvent.click(screen.getByRole('radio', {name: 'Off'}));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        expect(props.actions.savePreferences).toHaveBeenCalledWith('user_id', [{
            user_id: 'user_id',
            category: Preferences.CATEGORY_DISPLAY_SETTINGS,
            name: Preferences.AUTOPLAY_GIFS_AND_EMOJIS,
            value: 'false',
        }]);
        expect(props.updateSection).toHaveBeenCalledWith('');
    });

    test('should not save the preference when the value did not change', async () => {
        const props = getProps('true');
        renderWithContext(<AutoplayGifsAndEmojis {...props}/>);

        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        expect(props.actions.savePreferences).not.toHaveBeenCalled();
        expect(props.updateSection).toHaveBeenCalledWith('');
    });
});
