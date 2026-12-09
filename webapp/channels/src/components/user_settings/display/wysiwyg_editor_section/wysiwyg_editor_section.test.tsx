// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {UserProfile} from '@mattermost/types/users';

import {getPreferenceKey} from 'mattermost-redux/utils/preference_utils';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
import {Preferences} from 'utils/constants';

import WysiwygEditorSection from './wysiwyg_editor_section';

describe('components/user_settings/display/wysiwyg_editor_section', () => {
    const user = {id: 'user_id'} as UserProfile;
    const prefKey = getPreferenceKey(Preferences.CATEGORY_DISPLAY_SETTINGS, Preferences.WYSIWYG_EDITOR);

    const baseProps = {
        active: false,
        areAllSectionsInactive: true,
        onUpdateSection: jest.fn(),
        user,
        actions: {savePreferences: jest.fn()},
    };

    it('should default to markdown when the preference is not set', () => {
        renderWithContext(<WysiwygEditorSection {...baseProps} />);

        expect(screen.getByText('Rich text editing')).toBeInTheDocument();
        expect(screen.getByText('Markdown editing')).toBeInTheDocument();
    });

    it('should read the managed user preferences in admin mode', () => {
        renderWithContext(
            <WysiwygEditorSection
                {...baseProps}
                userPreferences={{
                    [prefKey]: {category: Preferences.CATEGORY_DISPLAY_SETTINGS, name: Preferences.WYSIWYG_EDITOR, user_id: user.id, value: 'true'},
                }}
            />,
        );

        expect(screen.getByText('Rich text editing (formatting appears as you type)')).toBeInTheDocument();
    });

    it('should save the selected editor for the user', async () => {
        const props = {...baseProps, active: true, actions: {savePreferences: jest.fn()}};
        renderWithContext(<WysiwygEditorSection {...props} />);

        await userEvent.click(screen.getByLabelText('Rich text editing (formatting appears as you type)'));
        await userEvent.click(screen.getByRole('button', {name: /save/i}));

        expect(props.actions.savePreferences).toHaveBeenCalledWith(user.id, [
            {
                user_id: user.id,
                category: Preferences.CATEGORY_DISPLAY_SETTINGS,
                name: Preferences.WYSIWYG_EDITOR,
                value: 'true',
            },
        ]);
        expect(props.onUpdateSection).toHaveBeenCalledWith('');
    });
});
