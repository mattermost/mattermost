// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {savePreferences} from 'mattermost-redux/actions/preferences';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import ComposerPlusTourTip, {COMPOSER_PLUS_TOUR_TIP_PREFERENCE} from './composer_plus_tour_tip';

jest.mock('mattermost-redux/actions/preferences', () => ({
    savePreferences: jest.fn(() => ({type: 'MOCK_SAVE_PREFERENCES'})),
}));

const WithPlusButton = ({formattingBarOpen}: {formattingBarOpen: boolean}) => (
    <div>
        <button id='agentComposerMenuButton'>{'Message options'}</button>
        <ComposerPlusTourTip formattingBarOpen={formattingBarOpen}/>
    </div>
);

describe('ComposerPlusTourTip', () => {
    it('opens when the pulsing dot is clicked and describes the closed-bar menu', async () => {
        renderWithContext(<WithPlusButton formattingBarOpen={false}/>);

        expect(screen.getByTestId('composer-plus-tour')).toBeInTheDocument();
        expect(screen.queryByText('Message options moved here')).not.toBeInTheDocument();

        await userEvent.click(screen.getByTestId('pulsating_dot'));

        expect(screen.getByText('Message options moved here')).toBeInTheDocument();
        expect(screen.getByText(/Attach files, add an emoji, set a priority/)).toBeInTheDocument();
    });

    it('says emoji, priority, and AI actions are in the formatting bar when that bar is open', async () => {
        renderWithContext(<WithPlusButton formattingBarOpen={true}/>);

        await userEvent.click(screen.getByTestId('pulsating_dot'));

        expect(screen.getByText('Attach files from this button. Emoji, message priority, and AI actions are in the formatting bar.')).toBeInTheDocument();
    });

    it('saves that the tip was seen when it is dismissed', async () => {
        renderWithContext(
            <WithPlusButton formattingBarOpen={false}/>,
            {
                entities: {
                    users: {
                        currentUserId: 'user-id',
                    },
                },
            },
        );

        await userEvent.click(screen.getByTestId('pulsating_dot'));
        await userEvent.click(screen.getByRole('button', {name: 'Got it'}));

        await waitFor(() => {
            expect(savePreferences).toHaveBeenCalledWith('user-id', [{
                user_id: 'user-id',
                category: COMPOSER_PLUS_TOUR_TIP_PREFERENCE,
                name: 'user-id',
                value: '1',
            }]);
        });
    });
});
