// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {savePreferences} from 'mattermost-redux/actions/preferences';
import {getPreferenceKey} from 'mattermost-redux/utils/preference_utils';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
import {Preferences} from 'utils/constants';

import WysiwygEditorTourTip, {WYSIWYG_EDITOR_TOUR_TIP_PREFERENCE} from './wysiwyg_editor_tour_tip';

jest.mock('mattermost-redux/actions/preferences', () => ({
    savePreferences: jest.fn(() => ({type: 'MOCK_SAVE_PREFERENCES'})),
}));

describe('WysiwygEditorTourTip', () => {
    const currentUserId = 'current_user_id';

    const makeState = (myPreferences = {}) => ({
        entities: {
            users: {currentUserId},
            preferences: {myPreferences},
        },
    });

    const openTip = async (container: HTMLElement) => {
        await userEvent.click(container.querySelector('.tour-tip__pulsating-dot-ctr')!);
    };

    beforeEach(() => {
        jest.mocked(savePreferences).mockClear();
    });

    it('should render nothing once the tip has been seen', () => {
        const {container} = renderWithContext(
            <WysiwygEditorTourTip anchorId='post_textbox'/>,
            makeState({
                [getPreferenceKey(WYSIWYG_EDITOR_TOUR_TIP_PREFERENCE, currentUserId)]: {
                    category: WYSIWYG_EDITOR_TOUR_TIP_PREFERENCE,
                    name: currentUserId,
                    user_id: currentUserId,
                    value: '1',
                },
            }),
        );

        expect(container).toBeEmptyDOMElement();
    });

    it('should enable the rich text editor and mark the tip seen on Try now', async () => {
        const {container} = renderWithContext(<WysiwygEditorTourTip anchorId='post_textbox'/>, makeState());

        await openTip(container);
        await userEvent.click(screen.getByRole('button', {name: 'Try now'}));

        expect(savePreferences).toHaveBeenCalledWith(currentUserId, [
            {user_id: currentUserId, category: WYSIWYG_EDITOR_TOUR_TIP_PREFERENCE, name: currentUserId, value: '1'},
            {user_id: currentUserId, category: Preferences.CATEGORY_DISPLAY_SETTINGS, name: Preferences.WYSIWYG_EDITOR, value: 'true'},
        ]);
    });

    it('should only mark the tip seen on Dismiss', async () => {
        const {container} = renderWithContext(<WysiwygEditorTourTip anchorId='post_textbox'/>, makeState());

        await openTip(container);
        await userEvent.click(screen.getByRole('button', {name: 'Dismiss'}));

        expect(savePreferences).toHaveBeenCalledWith(currentUserId, [
            {user_id: currentUserId, category: WYSIWYG_EDITOR_TOUR_TIP_PREFERENCE, name: currentUserId, value: '1'},
        ]);
    });

    it('shows Done on the last series step and only marks the tip seen', async () => {
        renderWithContext(
            <WysiwygEditorTourTip
                anchorId='post_textbox'
                series={{
                    tourSteps: {plus: 0, wysiwyg: 1, FINISHED: 999},
                    step: 1,
                    singleTip: false,
                    isLastStep: true,
                    startOpen: true,
                }}
            />,
            makeState(),
        );

        expect(screen.getByText('Try the rich text editor')).toBeInTheDocument();
        expect(document.getElementById('tipNextButton')).toHaveTextContent('Done');

        await userEvent.click(document.getElementById('tipNextButton')!);
        expect(savePreferences).toHaveBeenCalledWith(currentUserId, [
            {user_id: currentUserId, category: WYSIWYG_EDITOR_TOUR_TIP_PREFERENCE, name: currentUserId, value: '1'},
        ]);
    });

    it('shows Next mid-series without enabling rich text', async () => {
        const onAdvance = jest.fn();
        renderWithContext(
            <WysiwygEditorTourTip
                anchorId='post_textbox'
                series={{
                    tourSteps: {plus: 0, wysiwyg: 1, burn: 2, FINISHED: 999},
                    step: 1,
                    singleTip: false,
                    isLastStep: false,
                    startOpen: true,
                    onAdvance,
                }}
            />,
            makeState(),
        );

        expect(document.getElementById('tipNextButton')).toHaveTextContent('Next');
        await userEvent.click(document.getElementById('tipNextButton')!);
        expect(onAdvance).toHaveBeenCalledTimes(1);
        expect(savePreferences).toHaveBeenCalledWith(currentUserId, [
            {user_id: currentUserId, category: WYSIWYG_EDITOR_TOUR_TIP_PREFERENCE, name: currentUserId, value: '1'},
        ]);
    });

    it('ends the whole series on Close without enabling rich text', async () => {
        const onDismissSeries = jest.fn();
        const onAdvance = jest.fn();
        renderWithContext(
            <WysiwygEditorTourTip
                anchorId='post_textbox'
                series={{
                    tourSteps: {plus: 0, wysiwyg: 1, burn: 2, FINISHED: 999},
                    step: 1,
                    singleTip: false,
                    isLastStep: false,
                    startOpen: true,
                    onAdvance,
                    onDismissSeries,
                }}
            />,
            makeState(),
        );

        await userEvent.click(screen.getByRole('button', {name: 'Close'}));
        expect(onDismissSeries).toHaveBeenCalledTimes(1);
        expect(onAdvance).not.toHaveBeenCalled();
        expect(savePreferences).not.toHaveBeenCalled();
    });
});
